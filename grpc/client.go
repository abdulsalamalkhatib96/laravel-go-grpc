package grpc

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"time"

	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
)

type clientOptions struct {
	retry    *RetryPolicy
	unary    []gogrpc.UnaryClientInterceptor
	stream   []gogrpc.StreamClientInterceptor
	stats    stats.Handler
	statsSet bool
	statsErr error
	dialer   func(context.Context, string) (net.Conn, error)
}

type ClientOption func(*clientOptions)

func WithClientInterceptors(unary []gogrpc.UnaryClientInterceptor, stream []gogrpc.StreamClientInterceptor) ClientOption {
	return func(o *clientOptions) {
		o.unary = append(o.unary, unary...)
		o.stream = append(o.stream, stream...)
	}
}

// WithTLSContextDialer is for trusted application-owned transports such as bufconn.
// TLS verification still applies. It is not available in plaintext mode.
func WithTLSContextDialer(dialer func(context.Context, string) (net.Conn, error)) ClientOption {
	return func(o *clientOptions) { o.dialer = dialer }
}

// WithClientStats installs exactly one application-owned stats handler.
func WithClientStats(h stats.Handler) ClientOption {
	return func(o *clientOptions) {
		if h == nil || o.statsSet {
			o.statsErr = errors.New("exactly one non-nil stats handler may be installed")
			return
		}
		o.statsSet = true
		o.stats = h
	}
}

// Dial constructs a lazy channel. It does not prove reachability.
// Close the returned connection when the application shuts down.
func Dial(ctx context.Context, target string, cfg ClientConfig, options ...ClientOption) (*gogrpc.ClientConn, error) {
	if ctx == nil {
		return nil, errors.New("nil context")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(target) == "" {
		return nil, errors.New("empty gRPC target")
	}
	if cfg.TLS.Mode == LoopbackDev {
		host, port, err := net.SplitHostPort(target)
		if err != nil || !loopback(host) || port == "" {
			return nil, errors.New("plaintext requires a literal loopback target")
		}
		target = "passthrough:///" + target
	}
	creds, err := transport(cfg.TLS, false)
	if err != nil {
		return nil, err
	}
	var o clientOptions
	for _, option := range options {
		if option == nil {
			return nil, errors.New("nil client option")
		}
		option(&o)
	}
	if o.statsErr != nil {
		return nil, o.statsErr
	}
	for _, i := range o.unary {
		if i == nil {
			return nil, errors.New("nil client interceptor")
		}
	}
	for _, i := range o.stream {
		if i == nil {
			return nil, errors.New("nil client interceptor")
		}
	}
	unary := []gogrpc.UnaryClientInterceptor{unaryDeadline(cfg.DefaultTimeout)}
	if o.retry != nil {
		retry, err := o.retry.interceptor()
		if err != nil {
			return nil, err
		}
		unary = append(unary, retry)
	}
	unary = append(unary, o.unary...)
	opts := []gogrpc.DialOption{
		gogrpc.WithTransportCredentials(creds),
		gogrpc.WithMaxHeaderListSize(16 << 10),
		gogrpc.WithDisableRetry(),
		gogrpc.WithDisableServiceConfig(),
		gogrpc.WithDefaultCallOptions(gogrpc.MaxCallRecvMsgSize(cfg.MaxRecvBytes), gogrpc.MaxCallSendMsgSize(cfg.MaxSendBytes)),
		gogrpc.WithChainUnaryInterceptor(unary...),
		gogrpc.WithChainStreamInterceptor(append([]gogrpc.StreamClientInterceptor{streamDeadline(cfg.DefaultTimeout)}, o.stream...)...),
	}
	if o.dialer != nil {
		if cfg.TLS.Mode == LoopbackDev {
			return nil, errors.New("custom dialer is not permitted in plaintext mode")
		}
		opts = append(opts, gogrpc.WithContextDialer(o.dialer))
	}
	if cfg.TLS.Mode == LoopbackDev {
		// No DNS resolution, proxy, or resolver-selected address in plaintext mode.
		opts = append(opts, gogrpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "tcp", strings.TrimPrefix(target, "passthrough:///"))
		}))
	}
	if o.stats != nil {
		opts = append(opts, gogrpc.WithStatsHandler(o.stats))
	}
	conn, err := gogrpc.NewClient(target, opts...)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// WaitReady waits for transport connectivity, not application health.
func WaitReady(ctx context.Context, conn *gogrpc.ClientConn) error {
	if ctx == nil || conn == nil {
		return errors.New("context and connection are required")
	}
	conn.Connect()
	for {
		state := conn.GetState()
		switch state {
		case connectivity.Ready:
			return nil
		case connectivity.Shutdown:
			return errors.New("connection closed")
		}
		if !conn.WaitForStateChange(ctx, state) {
			return ctx.Err()
		}
	}
}

func unaryDeadline(d time.Duration) gogrpc.UnaryClientInterceptor {
	return func(ctx context.Context, method string, req, reply any, cc *gogrpc.ClientConn, invoke gogrpc.UnaryInvoker, opts ...gogrpc.CallOption) error {
		ctx, cancel := context.WithTimeout(ctx, d)
		defer cancel()
		return invoke(ctx, method, req, reply, cc, opts...)
	}
}

type timedStream struct {
	gogrpc.ClientStream
	cancel        context.CancelFunc
	serverStreams bool
}

func (s *timedStream) RecvMsg(m any) error {
	err := s.ClientStream.RecvMsg(m)
	if err != nil || !s.serverStreams {
		s.cancel()
	}
	return err
}

func (s *timedStream) SendMsg(m any) error {
	err := s.ClientStream.SendMsg(m)
	if err != nil && !errors.Is(err, io.EOF) {
		s.cancel()
	}
	return err
}

func streamDeadline(d time.Duration) gogrpc.StreamClientInterceptor {
	return func(ctx context.Context, desc *gogrpc.StreamDesc, cc *gogrpc.ClientConn, method string, streamer gogrpc.Streamer, opts ...gogrpc.CallOption) (gogrpc.ClientStream, error) {
		ctx, cancel := context.WithTimeout(ctx, d)
		s, err := streamer(ctx, desc, cc, method, opts...)
		if err != nil {
			cancel()
			return nil, err
		}
		return &timedStream{ClientStream: s, cancel: cancel, serverStreams: desc.ServerStreams}, nil
	}
}

// ForwardMetadata forwards only explicitly allowed correlation/trace headers.
// Authorization, cookies and arbitrary application headers are never forwarded.
func ForwardMetadata(ctx context.Context) context.Context {
	in, _ := metadata.FromIncomingContext(ctx)
	out, _ := metadata.FromOutgoingContext(ctx)
	out = out.Copy()
	if out == nil {
		out = metadata.MD{}
	}
	for _, key := range []string{"traceparent", "tracestate", "x-request-id"} {
		if values := in.Get(key); len(values) == 1 && len(values[0]) <= 512 {
			out.Set(key, values[0])
		}
	}
	return metadata.NewOutgoingContext(ctx, out)
}
