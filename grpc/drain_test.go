package grpc_test

import (
	"context"
	"testing"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	pb "google.golang.org/grpc/interop/grpc_testing"
)

func TestForcedDrain(t *testing.T) {
	sc := kit.DefaultServerConfig()
	sc.TLS.Mode = kit.LoopbackDev
	sc.GracePeriod = 100 * time.Millisecond
	l := tcpListener(t)
	server := start(t, sc, l)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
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
	stream, err := pb.NewTestServiceClient(conn).FullDuplexCall(auth(ctx))
	if err != nil {
		t.Fatal(err)
	}
	if err := stream.Send(&pb.StreamingOutputCallRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	// The server is blocked waiting for another message from an open stream.
	if err := server.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err == nil {
		t.Fatal("stream remained open after forced drain")
	}
}
