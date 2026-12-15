package grpc

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	gogrpc "google.golang.org/grpc"
)

type Registration func(gogrpc.ServiceRegistrar)

type service struct {
	desc *gogrpc.ServiceDesc
	impl any
}

type registry struct {
	names map[string]bool
	items []service
	err   error
}

func (r *registry) RegisterService(d *gogrpc.ServiceDesc, impl any) {
	if r.err != nil {
		return
	}
	if d == nil || d.ServiceName == "" {
		r.err = errors.New("missing service descriptor or name")
		return
	}
	if r.names[d.ServiceName] || d.ServiceName == LivenessService || d.ServiceName == "grpc.health.v1.Health" || strings.HasPrefix(d.ServiceName, "grpc.reflection.") {
		r.err = fmt.Errorf("duplicate or reserved service: %s", d.ServiceName)
		return
	}
	t := reflect.TypeOf(d.HandlerType)
	if t == nil || t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Interface || impl == nil || !reflect.TypeOf(impl).Implements(t.Elem()) {
		r.err = fmt.Errorf("invalid implementation for %s", d.ServiceName)
		return
	}
	v := reflect.ValueOf(impl)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.Interface:
		if v.IsNil() {
			r.err = errors.New("nil service implementation")
			return
		}
	}
	names := make(map[string]bool)
	for _, m := range d.Methods {
		if m.MethodName == "" || m.Handler == nil || names[m.MethodName] {
			r.err = errors.New("invalid or duplicate unary method")
			return
		}
		names[m.MethodName] = true
	}
	for _, m := range d.Streams {
		if m.StreamName == "" || m.Handler == nil || names[m.StreamName] {
			r.err = errors.New("invalid or duplicate stream method")
			return
		}
		names[m.StreamName] = true
	}
	// Snapshot slices so the caller cannot mutate validated registration data.
	copyDesc := *d
	copyDesc.Methods = append([]gogrpc.MethodDesc(nil), d.Methods...)
	copyDesc.Streams = append([]gogrpc.StreamDesc(nil), d.Streams...)
	r.names[d.ServiceName] = true
	r.items = append(r.items, service{&copyDesc, impl})
}

func collect(regs []Registration) (r *registry, err error) {
	defer func() {
		if recover() != nil {
			r = nil
			err = errors.New("service registration panicked")
		}
	}()
	r = &registry{names: make(map[string]bool)}
	for _, reg := range regs {
		if reg == nil {
			return nil, errors.New("nil service registration")
		}
		reg(r)
		if r.err != nil {
			return nil, r.err
		}
	}
	return r, nil
}
