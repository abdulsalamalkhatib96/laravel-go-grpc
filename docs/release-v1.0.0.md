# v1.0.0 — Stable gRPC core

Stable independent gRPC core: explicit server/client lifecycle, standard generated registration, unary and all streaming shapes, TLS/mTLS, secure identity policies, bounded request/metadata sizes, deadlines and retries, health/readiness/liveness, graceful drain, OpenTelemetry and sanitized status/logging.

The official Laravel Go v0.3.0 adapter is experimental while the framework is pre-1.0; framework compatibility is version-pinned and not covered by a stable upstream promise. The telemetry package uses pinned official otelgrpc and app-owned providers.

Minimum Go version: 1.27.5. Review the exact tagged commit's successful GitHub Actions runs for test, race, schema, fault/leak, license, security and load-profile evidence. CI measurements are not a production SLA.

Install with `go get github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc@v1.0.0`. Licensed under MIT with dependency notices subject to their original licenses. Read docs/operations.md before deployment. The publication workflow validates the exact main revision and green gates before creating the tag, then verifies independent tagged-module resolution before publishing release notes. Never rewrite a published version tag.

## Measured release-candidate baseline

The previous code-identical candidate (3c72d25b698ca2265dd4518e51725c86514d1c1e) passed all ten jobs. Its recorded TLS loopback profile: Linux/amd64, Go 1.27.5, 4 CPUs, 16 workers, 4,000 requests of 1 KiB, one reused connection; p50 0.538 ms, p95 1.335 ms, 24,379.7 requests/s, approximately 1.94 MiB post-run heap. [Evidence](https://github.com/abdulsalamalkhatib96/laravel-go-grpc/actions/runs/49490461854). These are CI measurements, not a production SLA.
