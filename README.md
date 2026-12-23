# ![Laravel Go gRPC • Service connections and health](https://raw.githubusercontent.com/abdulsalamalkhatib96/abdulsalamalkhatib96/main/banners/grpc.png)

[![Tagged v1.0.0](https://img.shields.io/badge/tag-v1.0.0-096879?style=flat-square)](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/tree/v1.0.0)
[![CI on main](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/actions/workflows/ci.yml)
[![License MIT](https://img.shields.io/badge/license-MIT-14324c?style=flat-square)](LICENSE)

[Example](#run-a-local-example) · [All 14 packages](https://github.com/abdulsalamalkhatib96/abdulsalamalkhatib96/blob/main/PACKAGES.md) · [Releases](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/releases) · [Issues](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/issues)

| Tagged version | Go module | Laravel Go target | Status |
| --- | --- | --- | --- |
| [v1.0.0](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/tree/v1.0.0) | 1.27.5+ | v0.3.0 | Stable core · experimental adapter |

Independent integration toolkit for official Laravel Go and grpc-go. **v1.0.0 — stable gRPC core.** The official Laravel Go adapter remains experimental and version-pinned. Use an immutable release tag rather than the development branch.

## Core

- Explicit server/connection ownership; no background listener during registration.
- TLS/mTLS required for network service; explicit literal TCP loopback development profile.
- Standard generated service registration and early duplicate detection.
- Unary and stream policy middleware (authentication, authorization, validation, recovery, correlation, bounded deadlines, global admission and per-identity budgets).
- Health/readiness and graceful shutdown; no reflection by default.
- Lazy client creation, transport readiness and connection reuse; no configured automatic retries; explicit idempotent unary retry policy.
- Optional official OpenTelemetry instrumentation with explicit providers and method allowlist, trace propagation and in-flight metrics.
- Strict Bearer verification adapter and verified mTLS URI SAN identity.

## Installation

Requires Go 1.27.5 or later.

```sh
go get github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc@v1.0.0
```

Optional packages: `auth`, `telemetry`, and `laravel` (experimental). See the [release notes](docs/release-v1.0.0.md) and [GitHub Releases](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/releases).

## Run a local example

Requires Go 1.27.5 (security baseline) and access to the Go module proxy.

    go mod tidy
    go run ./examples/basic
    go test ./...
    go test -race ./...

The example prints SERVING using the official gRPC health stub. It binds only to loopback and does not expose production credentials. Real TCP TLS/mTLS and TLS over bufconn tests use ephemeral test certificates. The four RPC shapes use the official grpc-go interop generated stubs.

## Laravel

The core does not import Laravel. The experimental [adapter](laravel) uses go.laravel.com v0.3.0 and the official Registrar.Services and App.Context APIs. Register laravel.New(config) as a framework package, obtain laravel.From(app.Context(ctx)), and explicitly create a server with Services.NewServer. Use WithApplicationContext(app) to scope RPC handlers without replacing their cancellation, identity, or deadline. Keep the application alive until the server drains. The [compatibility probe](examples/laravel) and real TCP adapter test cover the framework boundary.

## Generated Greeter example

Run `go run ./examples/greeter/server` in one terminal and `go run ./examples/greeter/client` in another. This demonstration intentionally binds only to loopback. All four RPC shapes are implemented using officially generated protobuf and gRPC stubs; Buf configuration is under `examples/greeter/proto`. For a reflection-free smoke test: `grpcurl -plaintext -import-path examples/greeter/proto -proto greeter/v1/greeter.proto -d '{"name":"Laravel"}' 127.0.0.1:50051 greeter.v1.GreeterService/Hello`.

For production, see [operations](docs/operations.md) and [dependency licensing](docs/licensing.md). The clean Laravel example is under [examples/laravel/app](examples/laravel/app). The named CI load and fault jobs report measured results.

See [compatibility](COMPATIBILITY.md), [configuration](docs/configuration.md), [architecture](docs/architecture.md), [troubleshooting](docs/troubleshooting.md) and [release gates](docs/release-gates.md).
