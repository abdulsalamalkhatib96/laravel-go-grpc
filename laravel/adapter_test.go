package laravel

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	framework "go.laravel.com"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type scopedGreeter struct {
	pb.UnimplementedGreeterServiceServer
	want   *Services
	exited chan error
}

func (s scopedGreeter) Hello(ctx context.Context, _ *pb.HelloRequest) (*pb.HelloResponse, error) {
	if From(ctx) != s.want || kit.CorrelationID(ctx) == "" {
		return nil, errors.New("missing application or RPC context")
	}
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("missing deadline")
	}
	p, ok := kit.PrincipalFrom(ctx)
	if !ok || p.ID != "test-user" {
		return nil, errors.New("missing principal")
	}
	return &pb.HelloResponse{Message: "scoped"}, nil
}

func (s scopedGreeter) Converse(stream gogrpc.BidiStreamingServer[pb.ConverseRequest, pb.ConverseResponse]) error {
	ctx := stream.Context()
	if From(ctx) != s.want || kit.CorrelationID(ctx) == "" {
		return errors.New("missing stream application context")
	}
	if _, ok := ctx.Deadline(); !ok {
		return errors.New("missing stream deadline")
	}
	p, ok := kit.PrincipalFrom(ctx)
	md, _ := metadata.FromIncomingContext(ctx)
	if !ok || p.ID != "test-user" || len(md.Get("x-fixture")) != 1 || md.Get("x-fixture")[0] != "stream" {
		return errors.New("missing stream identity or metadata")
	}
	req, err := stream.Recv()
	if err != nil {
		return err
	}
	if err := stream.Send(&pb.ConverseResponse{Message: req.GetName()}); err != nil {
		return err
	}
	<-ctx.Done()
	s.exited <- ctx.Err()
	return ctx.Err()
}

func TestApplicationRPC(t *testing.T) {
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	ext, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app, err := framework.New(framework.Options{Packages: []framework.Package{ext}})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	services := From(app.Context(context.Background()))
	opt, err := WithApplicationContext(app)
	if err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	server, err := services.NewServer([]kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterGreeterServiceServer(r, scopedGreeter{want: services, exited: exited})
	}}, opt, kit.WithPolicy(kit.Policy{
		Authenticate: func(context.Context) (kit.Principal, error) {
			return kit.Principal{ID: "test-user"}, nil
		},
	}))
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	server.SetReady(true)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, l) }()
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := server.Shutdown(shutdown); err != nil {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-shutdown.Done():
			t.Error(shutdown.Err())
		}
	}()
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, l.Addr().String(), cc)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	reply, err := pb.NewGreeterServiceClient(conn).Hello(ctx, &pb.HelloRequest{Name: "test"})
	if err != nil || reply.GetMessage() != "scoped" {
		t.Fatalf("RPC: %v, %v", reply, err)
	}

	streamCtx, cancelStream := context.WithCancel(metadata.AppendToOutgoingContext(ctx, "x-fixture", "stream"))
	defer cancelStream()
	stream, err := pb.NewGreeterServiceClient(conn).Converse(streamCtx)
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&pb.ConverseRequest{Name: "context"}); err != nil {
		t.Fatal(err)
	}
	response, err := stream.Recv()
	if err != nil || response.GetMessage() != "context" {
		t.Fatalf("stream RPC: %v, %v", response, err)
	}
	cancelStream()
	select {
	case err := <-exited:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("stream context cancellation: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("Laravel stream context did not observe cancellation")
	}
}
