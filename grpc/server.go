package grpc

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/stats"
)

type serverOptions struct {
	policy   Policy
	logger   *slog.Logger
	unary    []gogrpc.UnaryServerInterceptor
	stream   []gogrpc.StreamServerInterceptor
	stats    stats.Handler
	statsSet bool
	statsErr error
}

type ServerOption func(*serverOptions)

func WithPolicy(p Policy) ServerOption {
	return func(o *serverOptions) { o.policy = p }
}

func WithLogger(l *slog.Logger) ServerOption {
	return func(o *serverOptions) { o.logger = l }
}

func WithInterceptors(unary []gogrpc.UnaryServerInterceptor, stream []gogrpc.StreamServerInterceptor) ServerOption {
	return func(o *serverOptions) {
		o.unary = append(o.unary, unary...)
		o.stream = append(o.stream, stream...)
	}
}

// WithStats installs exactly one application-owned stats handler.
func WithStats(h stats.Handler) ServerOption {
	return func(o *serverOptions) {
		if h == nil || o.statsSet {
			o.statsErr = errors.New("exactly one non-nil stats handler may be installed")
			return
		}
		o.statsSet = true
		o.stats = h
	}
}

// LivenessService is independent of mandatory application dependencies.
const LivenessService = "grpc.liveness"

var ErrClosed = errors.New("gRPC server is closed")
var ErrAlreadyServing = errors.New("gRPC server is already serving")

type Server struct {
	cfg      ServerConfig
	raw      *gogrpc.Server
	health   *health.Server
	names    []string
	mu       sync.Mutex
	started  bool
	stopping bool
	ready    bool
	done     chan struct{}
	stopOnce sync.Once
}

func NewServer(cfg ServerConfig, regs []Registration, options ...ServerOption) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	creds, err := transport(cfg.TLS, true)
	if err != nil {
		return nil, err
	}
	reg, err := collect(regs)
	if err != nil {
		return nil, err
	}
	o := serverOptions{logger: slog.Default()}
	for _, option := range options {
		if option == nil {
			return nil, errors.New("nil server option")
		}
		option(&o)
	}
	if o.statsErr != nil {
		return nil, o.statsErr
	}
	if o.logger == nil {
		return nil, errors.New("nil logger")
	}
	if cfg.TLS.Mode != LoopbackDev && (o.policy.Authenticate == nil || o.policy.Authorize == nil) {
		return nil, errors.New("network services require explicit authentication and authorization policies")
	}
	for _, i := range o.unary {
		if i == nil {
			return nil, errors.New("nil unary interceptor")
		}
	}
	for _, i := range o.stream {
		if i == nil {
			return nil, errors.New("nil stream interceptor")
		}
	}
	s := &Server{cfg: cfg, health: health.NewServer(), done: make(chan struct{})}
	s.health.SetServingStatus(LivenessService, healthpb.HealthCheckResponse_NOT_SERVING)
	s.names = append(s.names, "")
	for _, svc := range reg.items {
		s.names = append(s.names, svc.desc.ServiceName)
	}
	for _, name := range s.names {
		s.health.SetServingStatus(name, healthpb.HealthCheckResponse_NOT_SERVING)
	}
	gate := make(chan struct{}, cfg.MaxConcurrentRPCs)
	u, st := serverInterceptors(cfg, o.policy, o.logger, gate, s.admitting)
	opts := []gogrpc.ServerOption{
		gogrpc.Creds(creds),
		gogrpc.MaxHeaderListSize(16 << 10),
		gogrpc.MaxRecvMsgSize(cfg.MaxRecvBytes),
		gogrpc.MaxSendMsgSize(cfg.MaxSendBytes),
		gogrpc.MaxConcurrentStreams(uint32(cfg.MaxConcurrentRPCs)),
		gogrpc.KeepaliveEnforcementPolicy(keepalive.EnforcementPolicy{MinTime: 5 * time.Minute, PermitWithoutStream: false}),
		gogrpc.ChainUnaryInterceptor(append(u, o.unary...)...),
		gogrpc.ChainStreamInterceptor(append(st, o.stream...)...),
	}
	if o.stats != nil {
		opts = append(opts, gogrpc.StatsHandler(o.stats))
	}
	s.raw = gogrpc.NewServer(opts...)
	for _, svc := range reg.items {
		s.raw.RegisterService(svc.desc, svc.impl)
	}
	healthpb.RegisterHealthServer(s.raw, s.health)
	if cfg.Reflection {
		reflection.Register(s.raw)
	}
	return s, nil
}

func (s *Server) admitting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.started && s.ready && !s.stopping
}

// SetReady is called by the application after checking mandatory dependencies.
// Readiness cannot be restored after shutdown starts.
func (s *Server) SetReady(ready bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return
	}
	s.ready = ready
	s.publishReadiness()
}

func (s *Server) publishReadiness() {
	state := healthpb.HealthCheckResponse_NOT_SERVING
	if s.started && s.ready && !s.stopping {
		state = healthpb.HealthCheckResponse_SERVING
	}
	for _, name := range s.names {
		s.health.SetServingStatus(name, state)
	}
}

// Serve takes ownership of listener only on successful admission to the lifecycle.
// It blocks until grpc-go stops serving. A Server is single-use.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	if ctx == nil || listener == nil {
		return errors.New("context and listener are required")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.cfg.TLS.Mode == LoopbackDev {
		addr, ok := listener.Addr().(*net.TCPAddr)
		if !ok || !addr.IP.IsLoopback() {
			return errors.New("plaintext listener must bind TCP loopback")
		}
	}
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return ErrClosed
	}
	if s.started {
		s.mu.Unlock()
		return ErrAlreadyServing
	}
	s.started = true
	s.health.SetServingStatus(LivenessService, healthpb.HealthCheckResponse_SERVING)
	s.publishReadiness()
	s.mu.Unlock()

	exited := make(chan struct{})
	defer close(exited)
	go func() {
		select {
		case <-ctx.Done():
			s.beginShutdown()
		case <-exited:
		}
	}()
	err := s.raw.Serve(listener)
	_ = listener.Close()
	s.mu.Lock()
	intentional := s.stopping
	s.mu.Unlock()
	if !intentional {
		s.beginShutdown()
	}
	<-s.done
	if intentional && (err == nil || errors.Is(err, gogrpc.ErrServerStopped)) {
		return nil
	}
	return err
}

func (s *Server) beginShutdown() {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		s.ready = false
		s.health.Shutdown()
		s.mu.Unlock()
		go func() {
			defer close(s.done)
			drained := make(chan struct{})
			go func() {
				s.raw.GracefulStop()
				close(drained)
			}()
			timer := time.NewTimer(s.cfg.GracePeriod)
			defer timer.Stop()
			select {
			case <-drained:
			case <-timer.C:
				s.raw.Stop()
				// A handler that ignores cancellation is application-owned;
				// the supervisor need not wait forever for it.
			}
		}()
	})
}

// Shutdown initiates one shared bounded drain. A caller's cancellation stops
// waiting but does not alter the shared grace period.
func (s *Server) Shutdown(ctx context.Context) error {
	if ctx == nil {
		return errors.New("nil context")
	}
	s.beginShutdown()
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
