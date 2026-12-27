//go:build infra

package objectstorage_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/bruli-lab/bonsaiKeeper/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

const (
	seaweedImage = "chrislusf/seaweedfs:4.52"
	accessKey    = "bonsai"
	secretKey    = "bonsai-secret"
)

// endpoint and hostIP are not loopback addresses, because the backup client refuses to connect to those.
var endpoint, hostIP string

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
	ip, err := container.ContainerIP(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	address := net.JoinHostPort(ip, "8333")
	endpoint = "http://" + address
	if hostIP, err = localIP(ctx, address); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// localIP returns the address of this machine that reaches the given one; UDP sends nothing when it connects.
func localIP(ctx context.Context, address string) (string, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "udp", address)
	if err != nil {
		return "", err
	}
	host, _, err := net.SplitHostPort(conn.LocalAddr().String())
	return host, errors.Join(err, conn.Close())
}

func newServer(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", net.JoinHostPort(hostIP, "0"))
	require.NoError(t, err)
	server := httptest.NewUnstartedServer(handler)
	require.NoError(t, server.Listener.Close())
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)
	return server
}

func storageConfig(bucket string) *config.Storage {
	return &config.Storage{Endpoint: endpoint, Region: "us-east-1", Bucket: bucket, AccessKey: accessKey, SecretKey: secretKey}
}
