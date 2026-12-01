package objectstorage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/bruli-lab/bonsaiKeeper/internal/domain/photo"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

const requestTimeout = time.Minute

type S3 struct {
	client *s3.Client
	bucket string
	tracer trace.Tracer
}

func New(c *config.Storage, tracer trace.Tracer) *S3 {
	client := s3.New(s3.Options{
		Region:                     c.Region,
		BaseEndpoint:               aws.String(c.Endpoint),
		UsePathStyle:               true,
		Credentials:                credentials.NewStaticCredentialsProvider(c.AccessKey, c.SecretKey, ""),
		HTTPClient:                 &http.Client{Timeout: requestTimeout},
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})
	return &S3{client: client, bucket: c.Bucket, tracer: tracer}
}

func Key(id uuid.UUID, size photo.Size) string {
	return "photos/" + id.String() + "/" + size.String()
}

func (s *S3) EnsureBucket(ctx context.Context) error {
	ctx, span := s.tracer.Start(ctx, "S3.EnsureBucket", trace.WithAttributes(attribute.String("s3.bucket", s.bucket)))
	defer span.End()
	_, err := s.client.HeadBucket(ctx, &s3.HeadBucketInput{Bucket: aws.String(s.bucket)})
	if err == nil {
		span.SetStatus(codes.Ok, "bucket found")
		return nil
	}
	if !isMissing(err) {
		return recordError(span, fmt.Errorf("failed to check the bucket %s: %w", s.bucket, err))
	}
	if _, err = s.client.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String(s.bucket)}); err != nil {
		return recordError(span, fmt.Errorf("failed to create the bucket %s: %w", s.bucket, err))
	}
	span.SetStatus(codes.Ok, "bucket created")
	return nil
}

func (s *S3) Put(ctx context.Context, id uuid.UUID, size photo.Size, contentType string, data []byte) error {
	key := Key(id, size)
	ctx, span := s.tracer.Start(ctx, "S3.Put", trace.WithAttributes(attribute.String("s3.key", key), attribute.Int("s3.bytes", len(data))))
	defer span.End()
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:        aws.String(s.bucket),
		Key:           aws.String(key),
		ContentType:   aws.String(contentType),
		ContentLength: aws.Int64(int64(len(data))),
		Body:          bytes.NewReader(data),
	})
	if err != nil {
		return recordError(span, fmt.Errorf("failed to store %s: %w", key, err))
	}
	span.SetStatus(codes.Ok, "object stored")
	return nil
}

func (s *S3) Get(ctx context.Context, id uuid.UUID, size photo.Size) (io.ReadCloser, error) {
	key := Key(id, size)
	ctx, span := s.tracer.Start(ctx, "S3.Get", trace.WithAttributes(attribute.String("s3.key", key)))
	defer span.End()
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if isMissing(err) {
		return nil, recordError(span, photo.ErrNotFound)
	}
	if err != nil {
		return nil, recordError(span, fmt.Errorf("failed to read %s: %w", key, err))
	}
	span.SetStatus(codes.Ok, "object read")
	return out.Body, nil
}

func (s *S3) Delete(ctx context.Context, id uuid.UUID) error {
	ctx, span := s.tracer.Start(ctx, "S3.Delete", trace.WithAttributes(attribute.String("photo.id", id.String())))
	defer span.End()
	var errs []error
	for _, size := range photo.Sizes {
		key := Key(id, size)
		if _, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)}); err != nil && !isMissing(err) {
			errs = append(errs, fmt.Errorf("failed to delete %s: %w", key, err))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return recordError(span, err)
	}
	span.SetStatus(codes.Ok, "objects deleted")
	return nil
}

func isMissing(err error) bool {
	var apiErr smithy.APIError
	if !errors.As(err, &apiErr) {
		return false
	}
	switch apiErr.ErrorCode() {
	case "NoSuchKey", "NotFound", "NoSuchBucket":
		return true
	}
	return false
}

func recordError(span trace.Span, err error) error {
	span.RecordError(err)
	span.SetStatus(codes.Error, err.Error())
	return err
}
