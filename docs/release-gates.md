# Release gates and gap report

Initial repository was empty. The source implements the independent core and supplies real transport tests, but the authoring environment cannot resolve dependencies and runs Go 1.23.2. No local test execution, generated checksums, benchmarks or vulnerability results are claimed.

- v0.1.0: verify build, formatting, module locks, unit/integration/race/security gates, generated Greeter binaries and schema generation, stream cancellation/drain fault injection and goroutine checks.
- v0.2.0: official Laravel bootstrap probe, then framework adapter, real clean app with injected domain services and preserved RPC context. No fabricated framework API.
- v0.3.0: optional OTel implementation and trace propagation verification, explicitly idempotent retry policy, per-identity limits, protobuf schema CI and certificate rotation runbook.
- v1.0.0: compatibility matrix with actual supported versions, release review, load and fault tests, measured performance and clean consumer module resolution.

The CI resolves dependencies to run the build and then checks whether tracked module files are unchanged. Missing go.sum or indirect dependencies are intentionally a failed release gate, not silently ignored. No tag until the required gates pass and release is approved.
