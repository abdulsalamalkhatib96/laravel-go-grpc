package telemetry_test

import (
	"context"
	"net"
	"testing"
	"time"

	pb "github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/proto/greeter/v1"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/examples/greeter/service"
	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/telemetry"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	gogrpc "google.golang.org/grpc"
)

func TestTracePropagationAndSingleHandler(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithSpanProcessor(recorder))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		_ = mp.Shutdown(context.Background())
	})
	tc := telemetry.Config{TracerProvider: tp, MeterProvider: mp, Methods: []string{pb.GreeterService_Hello_FullMethodName}}
	sopt, err := telemetry.Server(tc)
	if err != nil {
		t.Fatal(err)
	}
	copt, err := telemetry.Client(tc)
	if err != nil {
		t.Fatal(err)
	}
	sc := kit.DefaultServerConfig()
	sc.TLS.Mode = kit.LoopbackDev
	if _, err := kit.NewServer(sc, nil, sopt, sopt); err == nil {
		t.Fatal("duplicate stats handlers accepted")
	}
	s, err := kit.NewServer(sc, []kit.Registration{func(r gogrpc.ServiceRegistrar) {
		pb.RegisterGreeterServiceServer(r, service.Greeter{})
	}}, sopt)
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
	s.SetReady(true)
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()
	defer func() {
		cancel()
		shutdown, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		if err := s.Shutdown(shutdown); err != nil {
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
	if _, err := kit.Dial(ctx, l.Addr().String(), cc, copt, copt); err == nil {
		t.Fatal("duplicate client stats handlers accepted")
	}
	conn, err := kit.Dial(ctx, l.Addr().String(), cc, copt)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	rpcCtx, root := tp.Tracer("test").Start(ctx, "root")
	rootID := root.SpanContext()
	_, err = pb.NewGreeterServiceClient(conn).Hello(rpcCtx, &pb.HelloRequest{Name: "otel"})
	root.End()
	if err != nil {
		t.Fatal(err)
	}
	// RPC completion can precede server stats.End by a scheduler tick.
	deadline := time.Now().Add(2 * time.Second)
	for len(recorder.Ended()) < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	spans := recorder.Ended()
	if len(spans) != 3 {
		t.Fatalf("expected root and exactly two RPC spans; got %d", len(spans))
	}
	var client, server sdktrace.ReadOnlySpan
	for _, span := range spans {
		if span.SpanKind() == trace.SpanKindClient {
			client = span
		}
		if span.SpanKind() == trace.SpanKindServer {
			server = span
		}
	}
	if client == nil || server == nil || client.Parent().SpanID() != rootID.SpanID() ||
		server.Parent().SpanID() != client.SpanContext().SpanID() ||
		server.SpanContext().TraceID() != rootID.TraceID() {
		t.Fatal("trace parentage not preserved")
	}
	var data metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &data); err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "laravel.grpc.server.active_requests" && m.Name != "laravel.grpc.client.active_requests" {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok || len(sum.DataPoints) != 1 || sum.DataPoints[0].Value != 0 {
				t.Fatalf("active request metric did not return to zero: %v", m)
			}
			found++
		}
	}
	if found != 2 {
		t.Fatal("missing active-request metrics")
	}
}
