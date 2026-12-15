// Package telemetry installs official OpenTelemetry grpc-go stats handlers.
// It never initializes global providers or starts exporters.
package telemetry

import (
	"context"
	"errors"
	"strings"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/stats"
)

// Config requires application-owned providers and an explicit allowlist to bound
// metric cardinality. Only W3C trace context is propagated, never baggage.
type Config struct {
	TracerProvider trace.TracerProvider
	MeterProvider  metric.MeterProvider
	Methods        []string
	PublicEndpoint bool
}

func Server(c Config) (kit.ServerOption, error) {
	h, err := handler(c, true)
	if err != nil {
		return nil, err
	}
	return kit.WithStats(h), nil
}

func Client(c Config) (kit.ClientOption, error) {
	h, err := handler(c, false)
	if err != nil {
		return nil, err
	}
	return kit.WithClientStats(h), nil
}

type methodKey struct{}

type boundedHandler struct {
	inner   stats.Handler
	allowed map[string]bool
	active  metric.Int64UpDownCounter
}

func (h *boundedHandler) TagRPC(ctx context.Context, info *stats.RPCTagInfo) context.Context {
	if !h.allowed[info.FullMethodName] {
		return ctx
	}
	ctx = context.WithValue(ctx, methodKey{}, info.FullMethodName)
	return h.inner.TagRPC(ctx, info)
}

func (h *boundedHandler) HandleRPC(ctx context.Context, event stats.RPCStats) {
	method, ok := ctx.Value(methodKey{}).(string)
	if !ok {
		return
	}
	attr := metric.WithAttributes(attribute.String("rpc.method", method))
	switch event.(type) {
	case *stats.Begin:
		h.active.Add(ctx, 1, attr)
	case *stats.End:
		h.active.Add(ctx, -1, attr)
	}
	h.inner.HandleRPC(ctx, event)
}

func (h *boundedHandler) TagConn(ctx context.Context, info *stats.ConnTagInfo) context.Context {
	return h.inner.TagConn(ctx, info)
}

func (h *boundedHandler) HandleConn(ctx context.Context, event stats.ConnStats) {
	h.inner.HandleConn(ctx, event)
}

func handler(c Config, server bool) (stats.Handler, error) {
	if c.TracerProvider == nil || c.MeterProvider == nil || len(c.Methods) == 0 || len(c.Methods) > 4096 {
		return nil, errors.New("explicit telemetry providers and method allowlist required")
	}
	if c.PublicEndpoint && !server {
		return nil, errors.New("public endpoint mode is server-only")
	}
	allowed := make(map[string]bool, len(c.Methods))
	for _, method := range c.Methods {
		parts := strings.Split(method, "/")
		if len(method) > 512 || len(parts) != 3 || parts[0] != "" || parts[1] == "" || parts[2] == "" || strings.ContainsAny(method, "*? \t\r\n") {
			return nil, errors.New("telemetry methods must be exact full RPC names")
		}
		allowed[method] = true
	}
	opts := []otelgrpc.Option{
		otelgrpc.WithTracerProvider(c.TracerProvider),
		otelgrpc.WithMeterProvider(c.MeterProvider),
		otelgrpc.WithPropagators(propagation.TraceContext{}),
	}
	side := "client"
	var inner stats.Handler
	if server {
		side = "server"
		if c.PublicEndpoint {
			opts = append(opts, otelgrpc.WithPublicEndpoint())
		}
		inner = otelgrpc.NewServerHandler(opts...)
	} else {
		inner = otelgrpc.NewClientHandler(opts...)
	}
	counter, err := c.MeterProvider.Meter("laravel-go-grpc").Int64UpDownCounter("laravel.grpc."+side+".active_requests", metric.WithUnit("{request}"))
	if err != nil {
		return nil, err
	}
	return &boundedHandler{inner: inner, allowed: allowed, active: counter}, nil
}
