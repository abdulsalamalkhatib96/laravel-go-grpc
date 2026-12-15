package service

import (
	"context"
	"errors"
	"io"
	"strings"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	gogrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Greeter struct {
	pb.UnimplementedGreeterServiceServer
}

func greet(ctx context.Context, name string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(name) > 128 || strings.TrimSpace(name) == "" {
		return "", status.Error(codes.InvalidArgument, "invalid name")
	}
	return "Hello, " + name, nil
}

func (Greeter) Hello(ctx context.Context, req *pb.HelloRequest) (*pb.HelloResponse, error) {
	message, err := greet(ctx, req.GetName())
	if err != nil {
		return nil, err
	}
	return &pb.HelloResponse{Message: message}, nil
}

func (Greeter) Watch(req *pb.WatchRequest, stream gogrpc.ServerStreamingServer[pb.WatchResponse]) error {
	for i := 0; i < 3; i++ {
		message, err := greet(stream.Context(), req.GetName())
		if err != nil {
			return err
		}
		if err := stream.Send(&pb.WatchResponse{Message: message}); err != nil {
			return err
		}
	}
	return nil
}

func (Greeter) Collect(stream gogrpc.ClientStreamingServer[pb.CollectRequest, pb.CollectResponse]) error {
	var count uint32
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return stream.SendAndClose(&pb.CollectResponse{Count: count})
		}
		if err != nil {
			return err
		}
		if _, err := greet(stream.Context(), req.GetName()); err != nil {
			return err
		}
		if count == 10000 {
			return status.Error(codes.ResourceExhausted, "too many messages")
		}
		count++
	}
}

func (Greeter) Converse(stream gogrpc.BidiStreamingServer[pb.ConverseRequest, pb.ConverseResponse]) error {
	for {
		req, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		message, err := greet(stream.Context(), req.GetName())
		if err != nil {
			return err
		}
		if err := stream.Send(&pb.ConverseResponse{Message: message}); err != nil {
			return err
		}
	}
}
