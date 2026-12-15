package grpc

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestStatusMapping(t *testing.T) {
	for _, code := range []codes.Code{
		codes.InvalidArgument, codes.Unauthenticated, codes.PermissionDenied,
		codes.NotFound, codes.AlreadyExists, codes.FailedPrecondition,
		codes.ResourceExhausted, codes.DeadlineExceeded, codes.Canceled,
		codes.Unavailable, codes.Internal,
	} {
		err := MapError(fmt.Errorf("wrapped: %w", &DomainError{Code: code, Cause: errors.New("secret SQL")}))
		if status.Code(err) != code || status.Convert(err).Message() == "secret SQL" {
			t.Fatalf("unexpected mapping: %v", err)
		}
	}
	if status.Code(MapError(context.Canceled)) != codes.Canceled {
		t.Fatal("cancellation not preserved")
	}
	if status.Code(MapError(errors.New("secret SQL"))) != codes.Internal {
		t.Fatal("unknown error not sanitized")
	}
}

func TestMetadataAllowlist(t *testing.T) {
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(
		"authorization", "secret",
		"cookie", "secret",
		"x-request-id", "abc",
		"traceparent", "trace",
	))
	out, _ := metadata.FromOutgoingContext(ForwardMetadata(ctx))
	if len(out.Get("authorization")) != 0 || len(out.Get("cookie")) != 0 || out.Get("x-request-id")[0] != "abc" {
		t.Fatal("metadata allowlist failed")
	}
}

func FuzzCorrelationID(f *testing.F) {
	f.Add("abc-123")
	f.Add("bad\nvalue")
	f.Add("")
	f.Fuzz(func(t *testing.T, value string) {
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-request-id", value))
		id := CorrelationID(correlate(ctx))
		if id != "" && !validID(id) {
			t.Fatal("unsafe correlation ID")
		}
	})
}
