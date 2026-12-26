package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/bruli-lab/bonsaiKeeper/internal/app"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/backup"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const (
	backupTimeout = 5 * time.Minute
	dialTimeout   = 10 * time.Second
)

type BackupStores struct {
	http   *http.Client
	tracer trace.Tracer
}

func NewBackupStores(tracer trace.Tracer) *BackupStores {
	dialer := &net.Dialer{Timeout: dialTimeout, Control: blockInternal}
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   dialTimeout,
		ExpectContinueTimeout: time.Second,
	}
	return &BackupStores{tracer: tracer, http: &http.Client{
		Timeout:       backupTimeout,
		Transport:     transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (s *BackupStores) Open(d *backup.Destination, secret backup.Secret) app.BackupStore {
	return &BackupStore{bucket: d.Bucket, tracer: s.tracer, client: s3.New(s3.Options{
		Region:                     d.Region,
		BaseEndpoint:               aws.String(d.Endpoint),
		UsePathStyle:               true,
		Credentials:                credentials.NewStaticCredentialsProvider(d.AccessKey, secret.Value(), ""),
		HTTPClient:                 s.http,
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})}
}

type BackupStore struct {
	client *s3.Client
	bucket string
	tracer trace.Tracer
}

func (s *BackupStore) List(ctx context.Context, prefix string) (map[string]int64, error) {
	ctx, span := s.tracer.Start(ctx, "BackupStore.List", trace.WithAttributes(attribute.String("s3.prefix", prefix)))
	defer span.End()
	found := map[string]int64{}
	pages := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(prefix)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, recordError(span, backupError("list "+prefix, err))
		}
		for i := range page.Contents {
			found[aws.ToString(page.Contents[i].Key)] = aws.ToInt64(page.Contents[i].Size)
		}
	}
	span.SetStatus(codes.Ok, "copied objects listed")
	return found, nil
}

func (s *BackupStore) Get(ctx context.Context, key string, limit int64) ([]byte, error) {
	ctx, span := s.tracer.Start(ctx, "BackupStore.Get", trace.WithAttributes(attribute.String("s3.key", key)))
	defer span.End()
	object, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return nil, recordError(span, backupError("read "+key, err))
	}
	data, err := io.ReadAll(io.LimitReader(object.Body, limit+1))
	if err = errors.Join(err, object.Body.Close()); err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read %s: %w: %w", key, backup.ErrUnreachable, err))
	}
	if int64(len(data)) > limit {
		return nil, recordError(span, fmt.Errorf("%s is too large: %w", key, backup.ErrInvalidCopy))
	}
	span.SetAttributes(attribute.Int("s3.bytes", len(data)))
	span.SetStatus(codes.Ok, "copied object read")
	return data, nil
}

func (s *BackupStore) Put(ctx context.Context, key, contentType string, data []byte) error {
	ctx, span := s.tracer.Start(ctx, "BackupStore.Put", trace.WithAttributes(attribute.String("s3.key", key), attribute.Int("s3.bytes", len(data))))
	defer span.End()
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key), ContentType: aws.String(contentType), ContentLength: aws.Int64(int64(len(data))),
		Body: bytes.NewReader(data),
	})
	if err != nil {
		return recordError(span, backupError("store "+key, err))
	}
	span.SetStatus(codes.Ok, "object copied")
	return nil
}

func (s *BackupStore) Delete(ctx context.Context, key string) error {
	ctx, span := s.tracer.Start(ctx, "BackupStore.Delete", trace.WithAttributes(attribute.String("s3.key", key)))
	defer span.End()
	if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil {
		return recordError(span, backupError("delete "+key, err))
	}
	span.SetStatus(codes.Ok, "copied object deleted")
	return nil
}

func backupError(action string, err error) error {
	return fmt.Errorf("failed to %s: %w: %w", action, backupCause(err), err)
}

func backupCause(err error) error {
	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.ErrorCode() {
		case "NoSuchBucket":
			return backup.ErrBucketNotFound
		case "NoSuchKey":
			return backup.ErrFileNotFound
		case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch", "Forbidden", "Unauthorized", "AuthorizationHeaderMalformed":
			return backup.ErrDenied
		}
	}
	var response *awshttp.ResponseError
	if !errors.As(err, &response) {
		return backup.ErrUnreachable
	}
	switch status := response.HTTPStatusCode(); {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return backup.ErrDenied
	case status == 0 || status >= http.StatusInternalServerError:
		return backup.ErrUnreachable
	default:
		return backup.ErrRejected
	}
}
