//go:build functional

package harness

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	seaweedImage     = "chrislusf/seaweedfs:4.52"
	storageAccessKey = "bonsai"
	storageSecretKey = "bonsai-secret"
)

var storageEndpoint string

func StartStorage(ctx context.Context) (cleanup func(), err error) {
	container, err := testcontainers.Run(ctx, seaweedImage,
		testcontainers.WithCmd("mini", "-dir=/data", "-s3.port=8333"),
		testcontainers.WithEnv(map[string]string{"AWS_ACCESS_KEY_ID": storageAccessKey, "AWS_SECRET_ACCESS_KEY": storageSecretKey}),
		testcontainers.WithExposedPorts("8333/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithPort("8333/tcp").
			WithStatusCodeMatcher(func(status int) bool { return status > 0 && status < 500 }).
			WithStartupTimeout(time.Minute)),
	)
	cleanup = func() { _ = testcontainers.TerminateContainer(container) }
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to start SeaweedFS: %w", err)
	}
	// The app refuses to copy to a loopback address, so the published port on localhost cannot be used.
	ip, err := container.ContainerIP(ctx)
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to read the SeaweedFS address: %w", err)
	}
	storageEndpoint = "http://" + net.JoinHostPort(ip, "8333")
	return cleanup, nil
}

func storageEnv() []string {
	bucket := "functional-" + strings.ReplaceAll(uuid.NewString(), "-", "")[:16]
	return []string{
		"STORAGE_ENDPOINT=" + storageEndpoint,
		"STORAGE_BUCKET=" + bucket,
		"STORAGE_ACCESS_KEY=" + storageAccessKey,
		"STORAGE_SECRET_KEY=" + storageSecretKey,
	}
}
