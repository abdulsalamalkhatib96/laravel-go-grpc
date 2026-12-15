package compatibility

import (
	"context"
	"testing"
	"time"

	laravel "go.laravel.com"
)

type services struct {
	Name string
}

type probe struct {
	value *services
}

func (p probe) Register(r *laravel.Registrar) error {
	r.Services(p.value)
	return nil
}

// Test the actual pinned public API before implementing a framework adapter.
func TestOfficialBootstrap(t *testing.T) {
	value := &services{Name: "grpc"}
	app, err := laravel.New(laravel.Options{Packages: []laravel.Package{probe{value: value}}})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := app.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	scoped := app.Context(ctx)
	if laravel.ServicesOf[*services](scoped) != value {
		t.Fatal("registered service did not preserve identity")
	}
	want, _ := ctx.Deadline()
	got, ok := scoped.Deadline()
	if !ok || !got.Equal(want) {
		t.Fatal("deadline changed")
	}
	cancel()
	select {
	case <-scoped.Done():
	case <-time.After(time.Second):
		t.Fatal("cancellation was not preserved")
	}
}
