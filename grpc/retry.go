package grpc

import (
	"context"
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// RetryPolicy opts in exact, application-certified idempotent unary RPCs.
// MaxAttempts includes the original attempt. Streaming is never retried.
type RetryPolicy struct {
	Methods     []string
	Codes       []codes.Code
	MaxAttempts int
	Backoff     time.Duration
	MaxBackoff  time.Duration
}

func WithRetryPolicy(p RetryPolicy) ClientOption {
	p.Methods = append([]string(nil), p.Methods...)
	p.Codes = append([]codes.Code(nil), p.Codes...)
	return func(o *clientOptions) { o.retry = &p }
}

func (p RetryPolicy) interceptor() (gogrpc.UnaryClientInterceptor, error) {
	if p.MaxAttempts < 2 || p.MaxAttempts > 5 || p.Backoff < time.Millisecond || p.MaxBackoff < p.Backoff || p.MaxBackoff > 30*time.Second || len(p.Methods) == 0 || len(p.Codes) == 0 {
		return nil, errors.New("invalid retry policy")
	}
	methods := make(map[string]bool, len(p.Methods))
	for _, m := range p.Methods {
		parts := strings.Split(m, "/")
		if len(parts) != 3 || parts[0] != "" || parts[1] == "" || parts[2] == "" || strings.ContainsAny(m, "*? \t\n") {
			return nil, errors.New("retry methods must be exact full RPC names")
		}
		methods[m] = true
	}
	retryable := make(map[codes.Code]bool, len(p.Codes))
	for _, code := range p.Codes {
		switch code {
		case codes.Unavailable, codes.ResourceExhausted, codes.Aborted:
			retryable[code] = true
		default:
			return nil, errors.New("unsupported retry status code")
		}
	}
	return func(ctx context.Context, method string, req, reply any, cc *gogrpc.ClientConn, invoke gogrpc.UnaryInvoker, opts ...gogrpc.CallOption) error {
		message, protobuf := reply.(proto.Message)
		if !methods[method] || !protobuf {
			return invoke(ctx, method, req, reply, cc, opts...)
		}
		delay := p.Backoff
		for attempt := 1; ; attempt++ {
			if err := ctx.Err(); err != nil {
				return status.FromContextError(err).Err()
			}
			err := invoke(ctx, method, req, reply, cc, opts...)
			if err == nil || attempt >= p.MaxAttempts || !retryable[status.Code(err)] {
				return err
			}
			// Full jitter with a single caller-owned deadline across all attempts.
			timer := time.NewTimer(time.Duration(rand.Int64N(int64(delay) + 1)))
			select {
			case <-ctx.Done():
				timer.Stop()
				return status.FromContextError(ctx.Err()).Err()
			case <-timer.C:
			}
			proto.Reset(message)
			delay = min(delay*2, p.MaxBackoff)
		}
	}, nil
}
