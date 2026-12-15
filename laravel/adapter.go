// Package laravel provides integration with the official Laravel Go framework.
package laravel

import (
	"context"
	"errors"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	framework "go.laravel.com"
	gogrpc "google.golang.org/grpc"
)

// Extension registers immutable configuration and explicit construction services.
// It never starts a listener or opens a connection.
type Extension struct {
	cfg kit.ServerConfig
}

func New(cfg kit.ServerConfig) (*Extension, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Extension{cfg: cfg}, nil
}

func (e *Extension) Register(r *framework.Registrar) error {
	if e == nil || r == nil {
		return errors.New("gRPC extension and registrar required")
	}
	r.Services(&Services{cfg: e.cfg})
	return nil
}

type Services struct {
	cfg kit.ServerConfig
}

// From resolves the service using Laravel's application context.
func From(ctx context.Context) *Services {
	return framework.ServicesOf[*Services](ctx)
}

func (s *Services) Config() kit.ServerConfig {
	return s.cfg
}

func (s *Services) NewServer(regs []kit.Registration, opts ...kit.ServerOption) (*kit.Server, error) {
	return kit.NewServer(s.cfg, regs, opts...)
}

type scopedStream struct {
	gogrpc.ServerStream
	ctx context.Context
}

func (s *scopedStream) Context() context.Context { return s.ctx }

// WithApplicationContext attaches the Laravel application context to authenticated
// RPC handlers. The caller owns app and must keep it alive until draining ends.
func WithApplicationContext(app *framework.App) (kit.ServerOption, error) {
	if app == nil {
		return nil, errors.New("Laravel application required")
	}
	unary := func(ctx context.Context, req any, _ *gogrpc.UnaryServerInfo, handler gogrpc.UnaryHandler) (any, error) {
		return handler(app.Context(ctx), req)
	}
	stream := func(srv any, ss gogrpc.ServerStream, _ *gogrpc.StreamServerInfo, handler gogrpc.StreamHandler) error {
		return handler(srv, &scopedStream{ServerStream: ss, ctx: app.Context(ss.Context())})
	}
	return kit.WithInterceptors([]gogrpc.UnaryServerInterceptor{unary}, []gogrpc.StreamServerInterceptor{stream}), nil
}
