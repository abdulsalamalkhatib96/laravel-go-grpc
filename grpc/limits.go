package grpc

import (
	"context"
	"errors"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// IdentityLimits bounds admission for authenticated principals. A zero value
// disables the optional per-identity budget; the global budget always applies.
type IdentityLimits struct {
	RequestsPerSecond int
	Burst             int
	MaxConcurrent     int
	MaxIdentities     int
	IdleTTL           time.Duration
}

func DefaultIdentityLimits() IdentityLimits {
	return IdentityLimits{RequestsPerSecond: 100, Burst: 200, MaxConcurrent: 32, MaxIdentities: 4096, IdleTTL: 5 * time.Minute}
}

func (c IdentityLimits) validate() error {
	if c == (IdentityLimits{}) {
		return nil
	}
	if c.RequestsPerSecond < 1 || c.RequestsPerSecond > 1000000 || c.Burst < 1 || c.Burst > 1000000 || c.MaxConcurrent < 1 || c.MaxConcurrent > 65535 || c.MaxIdentities < 1 || c.MaxIdentities > 65536 || c.IdleTTL <= 0 {
		return errors.New("invalid identity limits")
	}
	return nil
}

type identityBucket struct {
	tokens float64
	active int
	last   time.Time
}

type identityLimiter struct {
	cfg     IdentityLimits
	mu      sync.Mutex
	buckets map[string]*identityBucket
}

func newIdentityLimiter(cfg IdentityLimits) *identityLimiter {
	return &identityLimiter{cfg: cfg, buckets: make(map[string]*identityBucket)}
}

func (l *identityLimiter) refill(b *identityBucket, now time.Time) {
	b.tokens = min(float64(l.cfg.Burst), b.tokens+now.Sub(b.last).Seconds()*float64(l.cfg.RequestsPerSecond))
	b.last = now
}

func (l *identityLimiter) acquire(ctx context.Context) (func(), error) {
	p, authenticated := PrincipalFrom(ctx)
	if !authenticated || l.cfg == (IdentityLimits{}) {
		return func() {}, nil
	}
	if len(p.ID) > 256 {
		return nil, status.Error(codes.Unauthenticated, "invalid identity")
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	b := l.buckets[p.ID]
	if b == nil {
		if len(l.buckets) >= l.cfg.MaxIdentities {
			for id, candidate := range l.buckets {
				elapsed := now.Sub(candidate.last)
				if candidate.active == 0 && elapsed >= l.cfg.IdleTTL && candidate.tokens+elapsed.Seconds()*float64(l.cfg.RequestsPerSecond) >= float64(l.cfg.Burst) {
					delete(l.buckets, id)
					break
				}
			}
			if len(l.buckets) >= l.cfg.MaxIdentities {
				return nil, status.Error(codes.ResourceExhausted, "identity capacity exhausted")
			}
		}
		b = &identityBucket{tokens: float64(l.cfg.Burst), last: now}
		l.buckets[p.ID] = b
	}
	l.refill(b, now)
	if b.tokens < 1 || b.active >= l.cfg.MaxConcurrent {
		return nil, status.Error(codes.ResourceExhausted, "identity capacity exhausted")
	}
	b.tokens--
	b.active++
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			b.active--
		})
	}, nil
}
