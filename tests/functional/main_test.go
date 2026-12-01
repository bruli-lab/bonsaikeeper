//go:build functional

package functional_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/tests/harness"
)

var (
	adminURL string
	ntfyURL  string
)

func TestMain(m *testing.M) {
	os.Exit(run(m))
}

func run(m *testing.M) int {
	ctx := context.Background()
	cleanBinary, err := harness.BuildApp(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer cleanBinary()
	dsn, terminate, err := harness.StartPostgres(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer terminate()
	stopStorage, err := harness.StartStorage(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stopStorage()
	endpoint, stopNtfy, err := harness.StartNtfy(ctx)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stopNtfy()
	ntfyURL = endpoint
	adminURL = dsn
	return m.Run()
}
