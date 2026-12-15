package grpc_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	authkit "github.com/abdulsalamalkhatib96/laravel-go-grpc/auth"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/grpctest"
	"go.uber.org/goleak"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	pb "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/status"
)

func serveFixture(t testing.TB, cfg kit.ServerConfig, regs []kit.Registration, opts ...kit.ServerOption) (*kit.Server, string, func()) {
	t.Helper()
	s, err := kit.NewServer(cfg, regs, opts...)
	if err != nil {
		t.Fatal(err)
	}
	l := tcpListener(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	s.SetReady(true)
	go func() { done <- s.Serve(ctx, l) }()
	var stopped atomic.Bool
	stop := func() {
		if !stopped.CompareAndSwap(false, true) {
			return
		}
		cancel()
		shutdown, release := context.WithTimeout(context.Background(), cfg.GracePeriod+3*time.Second)
		defer release()
		if err := s.Shutdown(shutdown); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-shutdown.Done():
			t.Error("server supervisor failed to exit")
		}
		_ = l.Close()
	}
	t.Cleanup(stop)
	return s, l.Addr().String(), stop
}

func TestLivenessAndReceiveLimit(t *testing.T) {
	sc := kit.DefaultServerConfig()
	sc.TLS.Mode = kit.LoopbackDev
	sc.MaxRecvBytes = 1024
	s, target, stop := serveFixture(t, sc, []kit.Registration{registration}, kit.WithPolicy(policy()))
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, target, cc)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	h := healthpb.NewHealthClient(conn)
	s.SetReady(false)
	for name, expected := range map[string]healthpb.HealthCheckResponse_ServingStatus{
		"":                  healthpb.HealthCheckResponse_NOT_SERVING,
		kit.LivenessService: healthpb.HealthCheckResponse_SERVING,
	} {
		result, err := h.Check(auth(ctx), &healthpb.HealthCheckRequest{Service: name})
		if err != nil || result.GetStatus() != expected {
			t.Fatalf("health %q: %v %v", name, result, err)
		}
	}
	s.SetReady(true)
	// Client send cap is 4 MiB, server receive cap 1 KiB.
	_, err = pb.NewTestServiceClient(conn).UnaryCall(auth(ctx), &pb.SimpleRequest{
		Payload: &pb.Payload{Body: make([]byte, 2048)},
	})
	checkCode(t, err, codes.ResourceExhausted)
}

type faultService struct {
	pb.UnimplementedTestServiceServer
	calls   atomic.Int32
	entered chan struct{}
	exited  chan struct{}
}

func (s *faultService) UnaryCall(context.Context, *pb.SimpleRequest) (*pb.SimpleResponse, error) {
	if s.calls.Add(1) == 1 {
		return nil, status.Error(codes.Unavailable, "temporary")
	}
	return &pb.SimpleResponse{}, nil
}

func (s *faultService) FullDuplexCall(stream pb.TestService_FullDuplexCallServer) error {
	close(s.entered)
	defer close(s.exited)
	// Deliberately do not read. HTTP/2 flow control must bound the sender.
	<-stream.Context().Done()
	return stream.Context().Err()
}

func TestRealRetryAndBackpressure(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	sc := kit.DefaultServerConfig()
	sc.TLS.Mode = kit.LoopbackDev
	sc.GracePeriod = time.Second
	svc := &faultService{entered: make(chan struct{}), exited: make(chan struct{})}
	_, target, stop := serveFixture(t, sc, []kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterTestServiceServer(r, svc)
	}})
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, target, cc, kit.WithRetryPolicy(kit.RetryPolicy{
		Methods:     []string{pb.TestService_UnaryCall_FullMethodName},
		Codes:       []codes.Code{codes.Unavailable},
		MaxAttempts: 3,
		Backoff:     time.Millisecond,
		MaxBackoff:  10 * time.Millisecond,
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	client := pb.NewTestServiceClient(conn)
	if _, err := client.UnaryCall(ctx, &pb.SimpleRequest{}); err != nil || svc.calls.Load() != 2 {
		t.Fatalf("retry calls=%d, err=%v", svc.calls.Load(), err)
	}
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()
	stream, err := client.FullDuplexCall(streamCtx)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-svc.entered:
	case <-ctx.Done():
		t.Fatal("stream never entered")
	}
	const count = 128
	var sent atomic.Int32
	sendDone := make(chan error, 1)
	message := &pb.StreamingOutputCallRequest{Payload: &pb.Payload{Body: make([]byte, 1<<20)}}
	go func() {
		for i := 0; i < count; i++ {
			if err := stream.Send(message); err != nil {
				sendDone <- err
				return
			}
			sent.Add(1)
		}
		sendDone <- nil
	}()
	select {
	case err := <-sendDone:
		t.Fatalf("sender completed before backpressure: %v, sent=%d", err, sent.Load())
	case <-time.After(150 * time.Millisecond):
		if sent.Load() >= count {
			t.Fatal("unbounded stream buffering")
		}
	}
	cancelStream()
	select {
	case err := <-sendDone:
		if err == nil {
			t.Fatal("cancel did not interrupt sender")
		}
	case <-ctx.Done():
		t.Fatal("blocked send leaked")
	}
	select {
	case <-svc.exited:
	case <-ctx.Done():
		t.Fatal("server did not see stream cancellation")
	}
	t.Logf("FLOW_CONTROL messages_sent_before_cancel=%d payload_bytes=%d", sent.Load(), len(message.Payload.Body))
}

type malformedCodec struct{}

func (malformedCodec) Name() string                { return "proto" }
func (malformedCodec) Marshal(any) ([]byte, error) { return []byte{0xff}, nil }
func (malformedCodec) Unmarshal([]byte, any) error { return errors.New("unexpected response") }

func TestMalformedMessageRejected(t *testing.T) {
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	svc := &faultService{}
	_, target, stop := serveFixture(t, cfg, []kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterTestServiceServer(r, svc)
	}})
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, target, cc)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	_, err = pb.NewTestServiceClient(conn).UnaryCall(ctx, &pb.SimpleRequest{}, gogrpc.ForceCodec(malformedCodec{}))
	if err == nil || svc.calls.Load() != 0 {
		t.Fatalf("malformed input reached handler: calls=%d error=%v", svc.calls.Load(), err)
	}
}

func TestVerifiedIdentityAndCertificateRotation(t *testing.T) {
	oldPKI, newPKI := grpctest.NewPKI(t, false), grpctest.NewPKI(t, false)
	oldCA, err := os.ReadFile(oldPKI.Server.CAFile)
	if err != nil {
		t.Fatal(err)
	}
	newCA, err := os.ReadFile(newPKI.Server.CAFile)
	if err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "overlap.pem")
	if err := os.WriteFile(bundle, append(oldCA, newCA...), 0600); err != nil {
		t.Fatal(err)
	}
	verify, err := authkit.MTLSURI(map[string]string{"spiffe://example.test/client": "rotating-service"})
	if err != nil {
		t.Fatal(err)
	}
	for _, phase := range []struct {
		name   string
		server kit.TLSConfig
		client kit.TLSConfig
		accept bool
	}{
		{"old", oldPKI.Server, oldPKI.Client, true},
		{"overlap", newPKI.Server, oldPKI.Client, true},
		{"new", newPKI.Server, newPKI.Client, true},
		{"retired-root", newPKI.Server, oldPKI.Client, false},
	} {
		t.Run(phase.name, func(t *testing.T) {
			if phase.name == "overlap" {
				phase.server.CAFile, phase.client.CAFile = bundle, bundle
			}
			sc := kit.DefaultServerConfig()
			sc.TLS = phase.server
			sc.GracePeriod = time.Second
			_, target, stop := serveFixture(t, sc, nil, kit.WithPolicy(kit.Policy{
				Authenticate: verify,
				Authorize: func(_ context.Context, p kit.Principal, _ string) error {
					if p.ID != "rotating-service" {
						return errors.New("unexpected service identity")
					}
					return nil
				},
			}))
			defer stop()
			cc := kit.DefaultClientConfig()
			cc.TLS = phase.client
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			conn, err := kit.Dial(ctx, target, cc)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_, err = healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
			if (err == nil) != phase.accept {
				t.Fatalf("phase=%s accepted=%t error=%v", phase.name, err == nil, err)
			}
		})
	}
}
