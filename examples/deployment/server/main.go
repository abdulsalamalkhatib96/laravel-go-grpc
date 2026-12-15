// A fail-closed mTLS deployment example with separate application/probe identities.
package main

import (
	"context"
	"errors"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	authkit "github.com/abdulsalamalkhatib96/laravel-go-grpc/auth"
	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/service"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	gogrpc "google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func run() error {
	cfg, err := kit.LoadServerConfig()
	if err != nil {
		return err
	}
	if cfg.TLS.Mode != kit.MutualTLS || cfg.Reflection {
		return errors.New("deployment example requires mTLS and disables reflection")
	}
	appURI, probeURI := os.Getenv("GRPC_CLIENT_URI"), os.Getenv("GRPC_PROBE_URI")
	if appURI == "" || probeURI == "" || appURI == probeURI {
		return errors.New("distinct application and probe certificate URI identities required")
	}
	verify, err := authkit.MTLSURI(map[string]string{appURI: "application", probeURI: "probe"})
	if err != nil {
		return err
	}
	policy := kit.Policy{
		Authenticate: verify,
		Authorize: func(_ context.Context, principal kit.Principal, method string) error {
			switch method {
			case healthpb.Health_Check_FullMethodName:
				if principal.ID == "probe" || principal.ID == "application" {
					return nil
				}
			case pb.GreeterService_Hello_FullMethodName, pb.GreeterService_Watch_FullMethodName,
				pb.GreeterService_Collect_FullMethodName, pb.GreeterService_Converse_FullMethodName:
				if principal.ID == "application" {
					return nil
				}
			}
			return errors.New("method not authorized")
		},
	}
	s, err := kit.NewServer(cfg, []kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterGreeterServiceServer(r, service.Greeter{})
	}}, kit.WithPolicy(policy))
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", cfg.Address)
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s.SetReady(true)
	return s.Serve(ctx, l)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
