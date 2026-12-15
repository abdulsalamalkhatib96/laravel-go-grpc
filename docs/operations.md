# Production operations

The runnable [mTLS deployment example](../examples/deployment) includes separate application/probe identities, a non-root example Dockerfile, and a real TLS smoke test in CI.

## Transport and ingress

Run a separate application-owned gRPC process. Bind explicitly; never enable loopback-dev outside a local demo. Terminate TLS only at a trusted boundary and re-encrypt to a backend that requires TLS. Configure HTTP/2 and ALPN h2 end to end, ingress streaming/idle timeout longer than the permitted RPC deadline, no arbitrary retries for writes, and connection reuse. A TCP port check alone is not an application health check.

The standard health service uses the empty service name for readiness and grpc.liveness for process liveness. Registering this reserved name is rejected. SetReady(false) when mandatory dependencies fail; it does not change liveness. Protect health methods by a separately authorized identity; Kubernetes native gRPC probes cannot supply TLS credentials or auth metadata, so use an authenticated exec probe or a dedicated trusted probe endpoint. Probes share the server admission budget; allow sufficient headroom to avoid probe-induced restart loops. Reflection is off by default; enable only with a method authorization policy for operator identities.

## Shutdown

Own SIGTERM/SIGINT at the entrypoint. Stop admission and mark unready before the transport drain; configure terminationGracePeriodSeconds longer than GracePeriod (default 20 seconds) plus the process's cleanup margin. Existing handlers must cooperate with cancellation. A Go library cannot kill an arbitrary non-cooperative goroutine; do not close shared dependencies while such handlers still access them.

## Certificate and credential rotation (rolling restart)

1. Issue a new server/client certificate and CA if required. Verify DNS/IP SAN, client URI SAN, EKU, validity, and key ownership. Store keys in restricted secret mounts; never commit or print them.
2. Add both the old and new CA to trust bundles on all affected clients and servers. Restart instances one at a time, verify authenticated health and RPCs.
3. Roll out new leaf certificate/key pairs. Drain old connections; gRPC TLS credentials are loaded at construction, not hot-reloaded.
4. Confirm new identity and monitor handshake/status errors, readiness and latency. Remove the retired CA only after old clients are gone; restart again.
5. If rollback is needed, restore overlap trust and the still-valid previous leaf. Never fall back to plaintext or disable hostname verification. Revocation policies and automated issuance belong to the application's PKI.

TestVerifiedIdentityAndCertificateRotation exercises old, overlapping, new, and retired trust roots with real mTLS, including verified URI SAN identity. Bearer verifier callbacks must validate signatures, issuer, audience, expiry and revocation according to application policy; the library intentionally does not implement JWT cryptography.

## OpenTelemetry

Construct application-owned tracer/meter providers and pass telemetry.Config to telemetry.Server and telemetry.Client, with an explicit list of generated FullMethodName constants. Install exactly one stats handler per side; duplicate registration is rejected. The library propagates W3C TraceContext, not baggage, and instruments allowlisted methods only. Set PublicEndpoint on a server at an untrusted trace boundary to link rather than parent remote spans. Duration/status metrics come from official otelgrpc; laravel.grpc.server.active_requests and laravel.grpc.client.active_requests count in-flight transport attempts. Never use raw identities, tokens, arbitrary metadata or payloads as dimensions. Exporter configuration and shutdown are application-owned.

## Benchmarking

The named load profile records Go/OS/architecture/CPU count, p50/p95 latency, throughput and allocation/heap metrics for 4,000 RPCs over one reused TLS/mTLS channel with 16 concurrent workers and 1 KiB payloads. Run on deployment hardware for capacity planning. It does not establish a production SLA. Fault tests separately check flow control, cancellation, malformed messages, receive size and trust-root rotation.
