//go:build infra

package objectstorage_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	seaweedImage = "chrislusf/seaweedfs:4.52"
	accessKey    = "bonsai"
	secretKey    = "bonsai-secret"
)

var endpoint string

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	container, err := testcontainers.Run(ctx, seaweedImage,
		testcontainers.WithCmd("mini", "-dir=/data", "-s3.port=8333"),
		testcontainers.WithEnv(map[string]string{"AWS_ACCESS_KEY_ID": accessKey, "AWS_SECRET_ACCESS_KEY": secretKey}),
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithPort("8333/tcp").
			WithStatusCodeMatcher(func(status int) bool { return status > 0 && status < 500 }).
			WithStartupTimeout(time.Minute)),
	)
	defer func() { _ = testcontainers.TerminateContainer(container) }()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if endpoint, err = container.PortEndpoint(ctx, "8333/tcp", "http"); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

func storageConfig(bucket string) *config.Storage {
	return &config.Storage{Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: accessKey, SecretKey: secretKey}
}
