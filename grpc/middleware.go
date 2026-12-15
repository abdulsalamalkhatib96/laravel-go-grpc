package grpc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"strings"
	"time"

	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type Principal struct {
	ID        string
	ExpiresAt time.Time
}

type principalKey struct{}
type correlationKey struct{}

func CorrelationID(ctx context.Context) string {
	id, _ := ctx.Value(correlationKey{}).(string)
	return id
}

func correlate(ctx context.Context) context.Context {
	md, _ := metadata.FromIncomingContext(ctx)
	values := md.Get("x-request-id")
	id := ""
	if len(values) == 1 && validID(values[0]) {
		id = values[0]
	}
	if id == "" {
		var raw [16]byte
		if _, err := rand.Read(raw[:]); err == nil {
			id = hex.EncodeToString(raw[:])
		}
	}
	return context.WithValue(ctx, correlationKey{}, id)
}

func validID(id string) bool {
	if len(id) == 0 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func builtIn(method string) bool {
	return strings.HasPrefix(method, "/grpc.health.v1.Health/") ||
		strings.HasPrefix(method, "/grpc.reflection.v1.ServerReflection/") ||
		strings.HasPrefix(method, "/grpc.reflection.v1alpha.ServerReflection/")
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}

// Policy is application-owned. Authentication establishes identity;
// authorization checks the full RPC method. Validation runs per inbound message.
type Policy struct {
	Authenticate func(context.Context) (Principal, error)
	Authorize    func(context.Context, Principal, string) error
	Validate     func(context.Context, any) error
}

func authenticate(ctx context.Context, p Policy, method string, stream bool) (context.Context, error) {
	var principal Principal
	if p.Authenticate != nil {
		var err error
		principal, err = p.Authenticate(ctx)
		if err != nil || principal.ID == "" {
			return ctx, status.Error(codes.Unauthenticated, "authentication failed")
		}
		if !principal.ExpiresAt.IsZero() {
			if !time.Now().Before(principal.ExpiresAt) {
				return ctx, status.Error(codes.Unauthenticated, "expired identity")
			}
			if deadline, ok := ctx.Deadline(); stream && (!ok || deadline.After(principal.ExpiresAt)) {
				return ctx, status.Error(codes.Unauthenticated, "stream exceeds identity lifetime")
			}
		}
		ctx = context.WithValue(ctx, principalKey{}, principal)
	}
	if p.Authorize != nil && p.Authorize(ctx, principal, method) != nil {
		return ctx, status.Error(codes.PermissionDenied, "permission denied")
	}
	return ctx, nil
}

type wrappedStream struct {
	gogrpc.ServerStream
	ctx      context.Context
	validate func(context.Context, any) error
}

func (s *wrappedStream) Context() context.Context { return s.ctx }

func (s *wrappedStream) RecvMsg(m any) error {
	if err := s.ServerStream.RecvMsg(m); err != nil {
		return err
	}
	if s.validate != nil && s.validate(s.ctx, m) != nil {
		return status.Error(codes.InvalidArgument, "invalid message")
	}
	return nil
}

func serverInterceptors(cfg ServerConfig, p Policy, logger *slog.Logger, gate chan struct{}, ready func() bool) ([]gogrpc.UnaryServerInterceptor, []gogrpc.StreamServerInterceptor) {
	limiter := newIdentityLimiter(cfg.IdentityLimits)
	recoverLog := func(method, id string, start time.Time, err *error) {
		if recover() != nil {
			*err = status.Error(codes.Internal, "internal error")
			logger.Error("gRPC handler panic", "method", method, "correlation_id", id)
		}
		*err = MapError(*err)
		logger.Info("gRPC completed", "method", method, "correlation_id", id, "code", status.Code(*err).String(), "duration", time.Since(start))
	}
	admit := func(method string) error {
		if !strings.HasPrefix(method, "/grpc.health.v1.Health/") && !ready() {
			return status.Error(codes.Unavailable, "not ready")
		}
		select {
		case gate <- struct{}{}:
			return nil
		default:
			return status.Error(codes.ResourceExhausted, "RPC capacity exhausted")
		}
	}
	u := func(ctx context.Context, req any, info *gogrpc.UnaryServerInfo, handler gogrpc.UnaryHandler) (resp any, err error) {
		ctx = correlate(ctx)
		defer recoverLog(info.FullMethod, CorrelationID(ctx), time.Now(), &err)
		if err = admit(info.FullMethod); err != nil {
			return nil, err
		}
		defer func() { <-gate }()
		ctx, cancel := context.WithTimeout(ctx, cfg.UnaryTimeout)
		defer cancel()
		ctx, err = authenticate(ctx, p, info.FullMethod, false)
		if err != nil {
			return nil, err
		}
		release, err := limiter.acquire(ctx)
		if err != nil {
			return nil, err
		}
		defer release()
		if p.Validate != nil && !builtIn(info.FullMethod) && p.Validate(ctx, req) != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid message")
		}
		return handler(ctx, req)
	}
	st := func(srv any, stream gogrpc.ServerStream, info *gogrpc.StreamServerInfo, handler gogrpc.StreamHandler) (err error) {
		ctx := correlate(stream.Context())
		defer recoverLog(info.FullMethod, CorrelationID(ctx), time.Now(), &err)
		if err = admit(info.FullMethod); err != nil {
			return err
		}
		defer func() { <-gate }()
		deadline, ok := ctx.Deadline()
		// Wrapping Context cannot interrupt grpc-go's blocked RecvMsg.
		// Enforce a real transport deadline supplied by the caller instead.
		if !ok || time.Until(deadline) > cfg.MaxStreamDuration {
			return status.Error(codes.InvalidArgument, "bounded stream deadline required")
		}
		ctx, err = authenticate(ctx, p, info.FullMethod, true)
		if err != nil {
			return err
		}
		release, err := limiter.acquire(ctx)
		if err != nil {
			return err
		}
		defer release()
		validate := p.Validate
		if builtIn(info.FullMethod) {
			validate = nil
		}
		return handler(srv, &wrappedStream{ServerStream: stream, ctx: ctx, validate: validate})
	}
	return []gogrpc.UnaryServerInterceptor{u}, []gogrpc.StreamServerInterceptor{st}
}
