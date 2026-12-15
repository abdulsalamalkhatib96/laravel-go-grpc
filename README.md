# laravel-go-grpc

Independent integration toolkit for official Laravel Go and grpc-go. **Unreleased development source. Not a verified production release.**

## Core

- Explicit server/connection ownership; no background listener during registration.
- TLS/mTLS required for network service; explicit literal TCP loopback development profile.
- Standard generated service registration and early duplicate detection.
- Unary and stream policy middleware (authentication, authorization, validation, recovery, correlation, bounded deadlines and global admission).
- Health/readiness and graceful shutdown; no reflection by default.
- Lazy client creation, transport readiness and connection reuse; no configured automatic retries.
- Optional stats handlers for application-provided instrumentation.

## Run a local example

Requires Go 1.27 (baseline) and access to the Go module proxy.

    go mod tidy
    go run ./examples/basic
    go test ./...
    go test -race ./...

The example prints SERVING using the official gRPC health stub. It binds only to loopback and does not expose production credentials. Real TCP TLS/mTLS and TLS over bufconn tests use ephemeral test certificates. The four RPC shapes use the official grpc-go interop generated stubs.

## Laravel

The core is independent. The separate [compatibility probe](examples/laravel) pins go.laravel.com v0.3.0 and checks actual framework registration, service access and context behavior. The adapter is not declared implemented or supported until the compatibility gate passes.

See [compatibility](COMPATIBILITY.md), [configuration](docs/configuration.md), [architecture](docs/architecture.md), [troubleshooting](docs/troubleshooting.md) and [release gaps](docs/release-gates.md).
