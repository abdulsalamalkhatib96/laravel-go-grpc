// Authenticated exec probe and optional application-RPC smoke client.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func run(service string, hello bool) error {
	target := os.Getenv("GRPC_TARGET")
	if target == "" {
		target = "127.0.0.1:50051"
	}
	cfg := kit.DefaultClientConfig()
	cfg.TLS = kit.TLSConfig{
		Mode:       kit.MutualTLS,
		CAFile:     os.Getenv("GRPC_CA_FILE"),
		CertFile:   os.Getenv("GRPC_CERT_FILE"),
		KeyFile:    os.Getenv("GRPC_KEY_FILE"),
		ServerName: os.Getenv("GRPC_SERVER_NAME"),
	}
	cfg.DefaultTimeout = 3 * time.Second
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	conn, err := kit.Dial(ctx, target, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		return err
	}
	if hello {
		res, err := pb.NewGreeterServiceClient(conn).Hello(ctx, &pb.HelloRequest{Name: "deployment"})
		if err != nil {
			return err
		}
		fmt.Println(res.GetMessage())
		return nil
	}
	res, err := healthpb.NewHealthClient(conn).Check(ctx, &healthpb.HealthCheckRequest{Service: service})
	if err != nil {
		return err
	}
	if res.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return errors.New("service is not serving")
	}
	fmt.Println(res.GetStatus())
	return nil
}

func main() {
	service := flag.String("service", "", "health service name; empty is readiness")
	hello := flag.Bool("hello", false, "call Greeter.Hello instead of health")
	flag.Parse()
	if err := run(*service, *hello); err != nil {
		log.Fatal(err)
	}
}
