package main

import (
	"context"
	"fmt"
	"log"
	"time"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
)

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg := kit.DefaultClientConfig()
	cfg.TLS.Mode = kit.LoopbackDev
	conn, err := kit.Dial(ctx, "127.0.0.1:50051", cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		return err
	}
	reply, err := pb.NewGreeterServiceClient(conn).Hello(ctx, &pb.HelloRequest{Name: "Laravel"})
	if err != nil {
		return err
	}
	fmt.Println(reply.GetMessage())
	return nil
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
