package grpc_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/grpctest"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	pb "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

type echo struct {
	pb.UnimplementedTestServiceServer
}

func (echo) UnaryCall(ctx context.Context, req *pb.SimpleRequest) (*pb.SimpleResponse, error) {
	if _, ok := kit.PrincipalFrom(ctx); !ok {
		return nil, errors.New("identity was not propagated")
	}
	switch string(req.GetPayload().GetBody()) {
	case "panic":
		panic("private database data")
	case "domain":
		return nil, &kit.DomainError{Code: codes.NotFound, Cause: errors.New("private database data")}
	case "wait":
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return &pb.SimpleResponse{Payload: req.GetPayload()}, nil
}

func (echo) StreamingOutputCall(req *pb.StreamingOutputCallRequest, stream pb.TestService_StreamingOutputCallServer) error {
	return stream.Send(&pb.StreamingOutputCallResponse{Payload: req.GetPayload()})
}

func (echo) StreamingInputCall(stream pb.TestService_StreamingInputCallServer) error {
	var total int32
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&pb.StreamingInputCallResponse{AggregatedPayloadSize: total})
		}
		if err != nil {
			return err
		}
		total += int32(len(req.GetPayload().GetBody()))
	}
}

func (echo) FullDuplexCall(stream pb.TestService_FullDuplexCallServer) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := stream.Send(&pb.StreamingOutputCallResponse{Payload: req.GetPayload()}); err != nil {
			return err
		}
	}
}

func registration(reg gogrpc.ServiceRegistrar) {
	pb.RegisterTestServiceServer(reg, &echo{})
}

func policy() kit.Policy {
	return kit.Policy{
		Authenticate: func(ctx context.Context) (kit.Principal, error) {
			md, _ := metadata.FromIncomingContext(ctx)
			values := md.Get("authorization")
			if len(values) != 1 || values[0] != "Bearer fixture-only" {
				return kit.Principal{}, errors.New("invalid fixture identity")
			}
			return kit.Principal{ID: "test", ExpiresAt: time.Now().Add(time.Hour)}, nil
		},
		Authorize: func(_ context.Context, _ kit.Principal, method string) error {
			if method == pb.TestService_UnimplementedCall_FullMethodName {
				return errors.New("denied")
			}
			return nil
		},
		Validate: func(_ context.Context, message any) error {
			if req, ok := message.(*pb.SimpleRequest); ok && string(req.GetPayload().GetBody()) == "invalid" {
				return errors.New("invalid input")
			}
			return nil
		},
	}
}

func auth(ctx context.Context) context.Context {
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Bearer fixture-only")
}

func tcpListener(t testing.TB) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func start(t testing.TB, cfg kit.ServerConfig, l net.Listener) *kit.Server {
	t.Helper()
	server, err := kit.NewServer(cfg, []kit.Registration{registration}, kit.WithPolicy(policy()))
	if err != nil {
		_ = l.Close()
		t.Fatal(err)
	}
	server.SetReady(true)
	done := make(chan error, 1)
	go func() { done <- server.Serve(context.Background(), l) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cfg.GracePeriod+5*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-ctx.Done():
			t.Error("Serve did not return")
		}
	})
	return server
}

func checkCode(t testing.TB, err error, want codes.Code) {
	t.Helper()
	if got := status.Code(err); got != want {
		t.Fatalf("code %v, want %v: %v", got, want, err)
	}
}

func TestTransportAndRPCShapes(t *testing.T) {
	for _, mode := range []string{"tcp-tls", "tcp-mtls", "bufconn-tls"} {
		t.Run(mode, func(t *testing.T) {
			pki := grpctest.NewPKI(t, false)
			sc, cc := kit.DefaultServerConfig(), kit.DefaultClientConfig()
			sc.TLS, cc.TLS = pki.Server, pki.Client
			sc.GracePeriod = time.Second
			sc.UnaryTimeout = 2 * time.Second
			cc.DefaultTimeout = 3 * time.Second
			if mode != "tcp-mtls" {
				sc.TLS.Mode = kit.TLSRequired
				cc.TLS.Mode = kit.TLSRequired
				cc.TLS.CertFile, cc.TLS.KeyFile = "", ""
			}
			var listener net.Listener
			var options []kit.ClientOption
			target := ""
			if mode == "bufconn-tls" {
				l := bufconn.Listen(1 << 20)
				listener = l
				target = "passthrough:///localhost:50051"
				options = append(options, kit.WithTLSContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
					return l.DialContext(ctx)
				}))
			} else {
				listener = tcpListener(t)
				target = listener.Addr().String()
			}
			server := start(t, sc, listener)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			conn, err := kit.Dial(ctx, target, cc, options...)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			if err := kit.WaitReady(ctx, conn); err != nil {
				t.Fatal(err)
			}
			c := pb.NewTestServiceClient(conn)
			h := healthpb.NewHealthClient(conn)
			check := func(want healthpb.HealthCheckResponse_ServingStatus) {
				t.Helper()
				result, err := h.Check(auth(ctx), &healthpb.HealthCheckRequest{})
				if err != nil || result.GetStatus() != want {
					t.Fatalf("health: %v %v", result, err)
				}
			}
			check(healthpb.HealthCheckResponse_SERVING)
			server.SetReady(false)
			check(healthpb.HealthCheckResponse_NOT_SERVING)
			_, err = c.UnaryCall(auth(ctx), &pb.SimpleRequest{})
			checkCode(t, err, codes.Unavailable)
			server.SetReady(true)
			_, err = c.UnaryCall(ctx, &pb.SimpleRequest{})
			checkCode(t, err, codes.Unauthenticated)
			_, err = c.UnimplementedCall(auth(ctx), &pb.Empty{})
			checkCode(t, err, codes.PermissionDenied)
			for _, tc := range []struct {
				body string
				code codes.Code
			}{{"panic", codes.Internal}, {"domain", codes.NotFound}, {"invalid", codes.InvalidArgument}} {
				_, err := c.UnaryCall(auth(ctx), &pb.SimpleRequest{Payload: &pb.Payload{Body: []byte(tc.body)}})
				checkCode(t, err, tc.code)
				if bytes.Contains([]byte(err.Error()), []byte("private database")) {
					t.Fatal("internal error leaked")
				}
			}
			payload := &pb.Payload{Body: []byte("hello")}
			for i := 0; i < 3; i++ {
				res, err := c.UnaryCall(auth(ctx), &pb.SimpleRequest{Payload: payload})
				if err != nil || !bytes.Equal(res.GetPayload().GetBody(), payload.Body) {
					t.Fatalf("unary echo: %v %v", res, err)
				}
			}
			download, err := c.StreamingOutputCall(auth(ctx), &pb.StreamingOutputCallRequest{Payload: payload})
			if err != nil {
				t.Fatal(err)
			}
			got, err := download.Recv()
			if err != nil || !bytes.Equal(got.GetPayload().GetBody(), payload.Body) {
				t.Fatalf("server stream: %v %v", got, err)
			}
			if _, err := download.Recv(); !errors.Is(err, io.EOF) {
				t.Fatalf("server stream end: %v", err)
			}
			upload, err := c.StreamingInputCall(auth(ctx))
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if err := upload.Send(&pb.StreamingInputCallRequest{Payload: payload}); err != nil {
					t.Fatal(err)
				}
			}
			agg, err := upload.CloseAndRecv()
			if err != nil || agg.GetAggregatedPayloadSize() != 10 {
				t.Fatalf("client stream: %v %v", agg, err)
			}
			duplex, err := c.FullDuplexCall(auth(ctx))
			if err != nil {
				t.Fatal(err)
			}
			if err := duplex.Send(&pb.StreamingOutputCallRequest{Payload: payload}); err != nil {
				t.Fatal(err)
			}
			both, err := duplex.Recv()
			if err != nil || !bytes.Equal(both.GetPayload().GetBody(), payload.Body) {
				t.Fatalf("bidi: %v %v", both, err)
			}
			if err := duplex.CloseSend(); err != nil {
				t.Fatal(err)
			}
			if _, err := duplex.Recv(); !errors.Is(err, io.EOF) {
				t.Fatalf("bidi end: %v", err)
			}
			short, stop := context.WithTimeout(auth(ctx), 80*time.Millisecond)
			defer stop()
			_, err = c.UnaryCall(short, &pb.SimpleRequest{Payload: &pb.Payload{Body: []byte("wait")}})
			checkCode(t, err, codes.DeadlineExceeded)
			tooLarge := &pb.SimpleRequest{Payload: &pb.Payload{Body: make([]byte, sc.MaxRecvBytes+1)}}
			_, err = c.UnaryCall(auth(ctx), tooLarge)
			checkCode(t, err, codes.ResourceExhausted)
		})
	}
}

func TestTLSRejection(t *testing.T) {
	for _, mode := range []string{"hostname", "untrusted-ca", "expired", "missing-client-cert"} {
		t.Run(mode, func(t *testing.T) {
			pki := grpctest.NewPKI(t, mode == "expired")
			sc, cc := kit.DefaultServerConfig(), kit.DefaultClientConfig()
			sc.TLS, cc.TLS = pki.Server, pki.Client
			sc.GracePeriod = time.Second
			cc.DefaultTimeout = time.Second
			switch mode {
			case "hostname":
				cc.TLS.ServerName = "not-localhost.invalid"
			case "untrusted-ca":
				cc.TLS.CAFile = grpctest.NewPKI(t, false).Client.CAFile
			case "missing-client-cert":
				cc.TLS.Mode = kit.TLSRequired
				cc.TLS.CertFile, cc.TLS.KeyFile = "", ""
			}
			l := tcpListener(t)
			start(t, sc, l)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			conn, err := kit.Dial(ctx, l.Addr().String(), cc)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_, err = healthpb.NewHealthClient(conn).Check(auth(ctx), &healthpb.HealthCheckRequest{})
			if err == nil {
				t.Fatal("invalid TLS identity accepted")
			}
		})
	}
}

func TestShutdownAndDuplicate(t *testing.T) {
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	cfg.GracePeriod = time.Second
	if _, err := kit.NewServer(cfg, []kit.Registration{registration, registration}); err == nil {
		t.Fatal("duplicate registration accepted")
	}
	s, err := kit.NewServer(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := 0; i < 3; i++ {
		if err := s.Shutdown(ctx); err != nil {
			t.Fatal(err)
		}
	}
	l := tcpListener(t)
	defer l.Close()
	if err := s.Serve(ctx, l); !errors.Is(err, kit.ErrClosed) {
		t.Fatalf("closed server: %v", err)
	}
}

func TestPlaintextRestrictions(t *testing.T) {
	sc := kit.DefaultServerConfig()
	sc.TLS.Mode = kit.LoopbackDev
	sc.Address = "0.0.0.0:50051"
	if _, err := kit.NewServer(sc, nil); err == nil {
		t.Fatal("plaintext public bind accepted")
	}
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	if _, err := kit.Dial(context.Background(), "example.org:50051", cc); err == nil {
		t.Fatal("plaintext remote target accepted")
	}
	sc.Address = "127.0.0.1:50051"
	s, err := kit.NewServer(sc, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	defer s.Shutdown(ctx)
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := s.Serve(ctx, l); err == nil {
		t.Fatal("plaintext public listener accepted")
	}
}
