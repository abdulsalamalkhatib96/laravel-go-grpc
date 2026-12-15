# Release gates and gap report

The initial repository was empty. The authoring environment cannot resolve Go dependencies; real GitHub Actions runners are used for compilation, schema generation and validation. No invented benchmarks or local test results.

- v0.1.0: independent core, official generated Greeter, transport and security tests, module locks, schema validation. Confirm final CI, cancellation/drain edge cases and explicit startup goroutine leak checks.
- v0.2.0: experimental official Laravel adapter with registration and RPC context bridge; actual RPC integration and pinned bootstrap probe. Verify complete dependency-injection example and all lifecycle/fault gates.
- v0.3.0: opt-in exact-method unary retry and bounded per-identity limits implemented; verify final tests. Optional stats hook available; dedicated OTel integration, propagation/duplicate-span verification, advanced auth and certificate rotation exercises remain release gates.
- v1.0.0: stable compatibility contract, dependency license review, deployment/load/fault tests, measured p50/p95 and clean consumer resolution.

No release tag until all gates for that milestone pass and owner approves publication. MIT is the proposed license subject to owner approval and dependency license review.
