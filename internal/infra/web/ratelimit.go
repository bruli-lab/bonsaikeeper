package web

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	loginAttemptEvery  = 12 * time.Second
	loginAttemptBurst  = 5
	globalAttemptEvery = 2 * time.Second
	globalAttemptBurst = 30
	maxLimiterKeys     = 10000
	globalLimiterKey   = "global"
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
