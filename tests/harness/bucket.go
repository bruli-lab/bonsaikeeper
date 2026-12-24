//go:build functional

package harness

import (
	"io"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

type Bucket struct {
	Endpoint  string
	Name      string
	AccessKey string
	SecretKey string
	client    *s3.Client
}

func NewBucket(t *testing.T) *Bucket {
	t.Helper()
	b := &Bucket{
		Endpoint: storageEndpoint, Name: "copy-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16], AccessKey: storageAccessKey, SecretKey: storageSecretKey,
	}
	b.client = s3.New(s3.Options{
		Region: "us-east-1", BaseEndpoint: aws.String(b.Endpoint), UsePathStyle: true,
		Credentials: credentials.NewStaticCredentialsProvider(b.AccessKey, b.SecretKey, ""),
	})
	_, err := b.client.CreateBucket(t.Context(), &s3.CreateBucketInput{Bucket: &b.Name})
	require.NoError(t, err)
	return b
}

func (b *Bucket) Files(t *testing.T) map[string]string {
	t.Helper()
	list, err := b.client.ListObjectsV2(t.Context(), &s3.ListObjectsV2Input{Bucket: &b.Name})
	require.NoError(t, err)
	files := map[string]string{}
	for i := range list.Contents {
		object, err := b.client.GetObject(t.Context(), &s3.GetObjectInput{Bucket: &b.Name, Key: list.Contents[i].Key})
		require.NoError(t, err)
		data, err := io.ReadAll(object.Body)
		require.NoError(t, err)
		require.NoError(t, object.Body.Close())
		files[aws.ToString(list.Contents[i].Key)] = string(data)
	}
	return files
}
