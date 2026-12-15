// A clean Laravel Go process sharing application-owned domain services.
// Run with go run ./examples/laravel/app (local loopback only).
package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	integration "github.com/abdulsalamalkhatib96/laravel-go-grpc/laravel"
	framework "go.laravel.com"
	gogrpc "google.golang.org/grpc"
)

type domain struct{ Prefix string }
type domainPackage struct{ value *domain }

func (p domainPackage) Register(r *framework.Registrar) error {
	r.Services(p.value)
	return nil
}

type greeter struct {
	pb.UnimplementedGreeterServiceServer
	domain *domain
}

func (g greeter) Hello(ctx context.Context, req *pb.HelloRequest) (*pb.HelloResponse, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &pb.HelloResponse{Message: fmt.Sprintf("%s, %s", g.domain.Prefix, req.GetName())}, nil
}

func run() error {
	cfg := kit.DefaultServerConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	extension, err := integration.New(cfg)
	if err != nil {
		return err
	}
	value := &domain{Prefix: "Hello from Laravel"}
	app, err := framework.New(framework.Options{Packages: []framework.Package{domainPackage{value}, extension}})
	if err != nil {
		return err
	}
	defer app.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	scope := app.Context(ctx)
	opt, err := integration.WithApplicationContext(app)
	if err != nil {
		return err
	}
	shared := framework.ServicesOf[*domain](scope)
	s, err := integration.From(scope).NewServer([]kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterGreeterServiceServer(r, greeter{domain: shared})
	}}, opt)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer listener.Close()
	s.SetReady(true)
	return s.Serve(ctx, listener)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
