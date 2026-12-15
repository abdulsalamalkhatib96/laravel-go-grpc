package grpc_test

import (
	"context"
	"net"
	"testing"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"go.uber.org/goleak"
)

func TestStartupAndFaultLeaks(t *testing.T) {
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	for i := 0; i < 10; i++ {
		cfg := kit.DefaultServerConfig()
		cfg.TLS.Mode = kit.LoopbackDev
		cfg.GracePeriod = 50 * time.Millisecond
		if _, err := kit.NewServer(cfg, []kit.Registration{registration, registration}); err == nil {
			t.Fatal("duplicate startup succeeded")
		}
		s, err := kit.NewServer(cfg, nil)
		if err != nil {
			t.Fatal(err)
		}
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		if other, err := net.Listen("tcp", l.Addr().String()); err == nil {
			other.Close()
			t.Fatal("port conflict not detected")
		}
		_ = l.Close()
		if err := s.Serve(context.Background(), l); err == nil {
			t.Fatal("closed listener must return a serve error")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if err := s.Shutdown(ctx); err != nil {
			cancel()
			t.Fatal(err)
		}
		cancel()
	}
}
