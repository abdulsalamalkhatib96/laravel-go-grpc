// A loopback-only demonstration. See docs for production TLS and authentication.
package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/service"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	gogrpc "google.golang.org/grpc"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	s, err := kit.NewServer(cfg, []kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterGreeterServiceServer(r, service.Greeter{})
	}})
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer listener.Close()
	s.SetReady(true)
	log.Printf("loopback demo listening on %s", listener.Addr())
	return s.Serve(ctx, listener)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
