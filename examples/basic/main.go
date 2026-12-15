// Run with go run ./examples/basic. This example is intentionally loopback-only.
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	server, err := kit.NewServer(cfg, nil)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	server.SetReady(true)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx, listener) }()
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), cfg.GracePeriod+time.Second)
		defer stop()
		_ = server.Shutdown(shutdown)
		<-done
	}()
	cc := kit.DefaultClientConfig()
	cc.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, listener.Addr().String(), cc)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		return err
	}
	res, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{})
	if err != nil {
		return err
	}
	fmt.Println(res.GetStatus())
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
