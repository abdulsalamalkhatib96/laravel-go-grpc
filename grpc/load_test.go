package grpc_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"github.com/abdulsalamalkhatib96/laravel-go-grpc/grpctest"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	pb "google.golang.org/grpc/interop/grpc_testing"
)

// Run explicitly in the load job. This is a finite TLS loopback profile,
// not a production capacity claim. No artificial latency pass threshold.
func TestLoadProfile(t *testing.T) {
	if os.Getenv("GRPC_LOAD_TEST") != "1" {
		t.Skip("run in the named load profile job")
	}
	const workers = 16
	const each = 250
	const total = workers * each
	const payloadBytes = 1024
	pki := grpctest.NewPKI(t, false)
	sc := kit.DefaultServerConfig()
	sc.TLS = pki.Server
	sc.IdentityLimits = kit.IdentityLimits{}
	_, target, stop := serveFixture(t, sc, []kit.Registration{registration},
		kit.WithPolicy(policy()), kit.WithLogger(slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cc := kit.DefaultClientConfig()
	cc.TLS = pki.Client
	conn, err := kit.Dial(ctx, target, cc)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := kit.WaitReady(ctx, conn); err != nil {
		t.Fatal(err)
	}
	client := pb.NewTestServiceClient(conn)
	if _, err := healthpb.NewHealthClient(conn).Check(auth(ctx), &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}
	request := &pb.SimpleRequest{Payload: &pb.Payload{Body: make([]byte, payloadBytes)}}
	for i := 0; i < 100; i++ {
		if _, err := client.UnaryCall(auth(ctx), request); err != nil {
			t.Fatal(err)
		}
	}
	latencies := make([]time.Duration, total)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	begin := time.Now()
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < each; i++ {
				started := time.Now()
				reply, err := client.UnaryCall(auth(ctx), request)
				latencies[worker*each+i] = time.Since(started)
				if err != nil || len(reply.GetPayload().GetBody()) != payloadBytes {
					errs <- fmt.Errorf("worker %d: response error %v", worker, err)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
	elapsed := time.Since(begin)
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	runtime.ReadMemStats(&after)
	slices.Sort(latencies)
	t.Logf("LOAD_PROFILE go=%s os=%s arch=%s cpus=%d gomaxprocs=%d workers=%d requests=%d bytes=%d connections=1 p50_us=%d p95_us=%d throughput_rps=%.1f elapsed_ms=%d allocated_bytes=%d heap_after_bytes=%d",
		runtime.Version(), runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.GOMAXPROCS(0), workers, total, payloadBytes,
		latencies[(total+1)/2-1].Microseconds(), latencies[(total*95+99)/100-1].Microseconds(), float64(total)/elapsed.Seconds(), elapsed.Milliseconds(),
		after.TotalAlloc-before.TotalAlloc, after.HeapAlloc)
}
