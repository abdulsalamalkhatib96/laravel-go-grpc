package grpc

import (
	"context"
	"testing"
	"time"

	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func TestRetryExplicitOnly(t *testing.T) {
	policy := RetryPolicy{
		Methods:     []string{"/test.Service/Read"},
		Codes:       []codes.Code{codes.Unavailable},
		MaxAttempts: 3,
		Backoff:     time.Millisecond,
		MaxBackoff:  4 * time.Millisecond,
	}
	retry, err := policy.interceptor()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		method string
		code   codes.Code
		calls  int
	}{
		{"/test.Service/Read", codes.Unavailable, 3},
		{"/test.Service/Write", codes.Unavailable, 1},
		{"/test.Service/Read", codes.PermissionDenied, 1},
	} {
		calls := 0
		err := retry(context.Background(), tc.method, &emptypb.Empty{}, &emptypb.Empty{}, nil, func(context.Context, string, any, any, *gogrpc.ClientConn, ...gogrpc.CallOption) error {
			calls++
			return status.Error(tc.code, "fixture")
		})
		if calls != tc.calls || status.Code(err) != tc.code {
			t.Fatalf("%s: calls=%d err=%v", tc.method, calls, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = retry(ctx, "/test.Service/Read", &emptypb.Empty{}, &emptypb.Empty{}, nil, func(context.Context, string, any, any, *gogrpc.ClientConn, ...gogrpc.CallOption) error {
		t.Fatal("invoked after cancellation")
		return nil
	})
	if status.Code(err) != codes.Canceled {
		t.Fatal(err)
	}
}

func TestIdentityBudget(t *testing.T) {
	cfg := IdentityLimits{RequestsPerSecond: 1, Burst: 2, MaxConcurrent: 1, MaxIdentities: 2, IdleTTL: time.Minute}
	l := newIdentityLimiter(cfg)
	ctx := func(id string) context.Context {
		return context.WithValue(context.Background(), principalKey{}, Principal{ID: id})
	}
	a, err := l.acquire(ctx("a"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.acquire(ctx("a")); status.Code(err) != codes.ResourceExhausted {
		t.Fatal("identity concurrency must be bounded", err)
	}
	b, err := l.acquire(ctx("b"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.acquire(ctx("c")); status.Code(err) != codes.ResourceExhausted {
		t.Fatal("identity map must be bounded", err)
	}
	b()
	a()
	a()
	a2, err := l.acquire(ctx("a"))
	if err != nil {
		t.Fatal(err)
	}
	a2()
	if _, err := l.acquire(ctx("a")); status.Code(err) != codes.ResourceExhausted {
		t.Fatal("rate must be bounded", err)
	}
}
