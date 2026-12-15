# v1.0.0 release candidate notes

Stable independent gRPC core: explicit server/client lifecycle, standard generated registration, unary and all streaming shapes, TLS/mTLS, secure identity policies, bounded request/metadata sizes, deadlines and retries, health/readiness/liveness, graceful drain, OpenTelemetry and sanitized status/logging.

The official Laravel Go v0.3.0 adapter is experimental while the framework is pre-1.0; framework compatibility is version-pinned and not covered by a stable upstream promise. The telemetry package uses pinned official otelgrpc and app-owned providers.

Minimum Go version: 1.27.5. Review the exact tagged commit's successful GitHub Actions runs for test, race, schema, fault/leak, license, security and load-profile evidence. CI measurements are not a production SLA.

Read docs/operations.md before deployment. MIT publication is subject to explicit owner approval. The manual release workflow validates the exact main revision and green gates before creating the tag, then verifies independent tagged-module resolution before publishing release notes. Never rewrite a published version tag.
