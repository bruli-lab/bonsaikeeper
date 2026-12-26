package objectstorage_test

import (
	"testing"

	"github.com/bruli-lab/bonsaiKeeper/internal/infra/objectstorage"
)

func TestBlockedAddress(t *testing.T) {
	t.Parallel()
	blocked := []string{
		"127.0.0.1:8333",
		"[::1]:8333",
		"169.254.169.254:80",
		"[fe80::1]:80",
		"0.0.0.0:80",
		"[::]:80",
	}
	allowed := []string{
		"192.168.1.10:9000",
		"10.1.2.3:9000",
		"172.16.0.5:9000",
		"8.8.8.8:443",
		"[2606:4700:4700::1111]:443",
	}
	for _, address := range blocked {
		if err := objectstorage.BlockedAddress(address); err == nil {
			t.Errorf("expected %q to be blocked, but it was allowed", address)
		}
	}
	for _, address := range allowed {
		if err := objectstorage.BlockedAddress(address); err != nil {
			t.Errorf("expected %q to be allowed, but it was blocked: %v", address, err)
		}
	}
}
