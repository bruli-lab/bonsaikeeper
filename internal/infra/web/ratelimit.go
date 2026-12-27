package web

import (
	"net"
	"net/http"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	loginAttemptEvery  = 12 * time.Second
	loginAttemptBurst  = 5
	clientAttemptEvery = 2 * time.Second
	clientAttemptBurst = 30
	clientIPv6Bits     = 64
	maxLimiterKeys     = 10000
)

type attemptLimiter struct {
	mu       sync.Mutex
	limiters map[string]*rate.Limiter
	every    time.Duration
	burst    int
}

func newAttemptLimiter(every time.Duration, burst int) *attemptLimiter {
	return &attemptLimiter{limiters: map[string]*rate.Limiter{}, every: every, burst: burst}
}

func (l *attemptLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	limiter, ok := l.limiters[key]
	if !ok {
		if len(l.limiters) >= maxLimiterKeys {
			l.limiters = map[string]*rate.Limiter{}
		}
		limiter = rate.NewLimiter(rate.Every(l.every), l.burst)
		l.limiters[key] = limiter
	}
	return limiter.Allow()
}

func (a *server) clientKey(r *http.Request) string {
	if a.opts.ClientIPHeader != "" {
		if address, err := netip.ParseAddr(r.Header.Get(a.opts.ClientIPHeader)); err == nil {
			return addressKey(address)
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func addressKey(address netip.Addr) string {
	address = address.Unmap().WithZone("")
	if address.Is4() {
		return address.String()
	}
	return netip.PrefixFrom(address, clientIPv6Bits).Masked().String()
}
