# Release gates

Release readiness requires the exact revision to pass all CI and Example schema jobs, including real TLS/mTLS, unit/race/fuzz, official framework integration, fault and goroutine checks, a recorded load profile, a dependency license policy, and independent public Go module resolution. No tag or production claim if any gate fails. The Laravel adapter is explicitly experimental while upstream remains pre-1.0. Core API stability and release publication are separate from the upstream adapter status.

The project uses Go 1.27.5 minimum, grpc-go v1.86.0, official Laravel Go v0.3.0, and pinned schema tools. The initial baseline passed CI after remediating dependency advisories. See the GitHub Actions results for each subsequent revision. The owner must approve publication and the proposed MIT license. A production capacity/SLA claim requires deployment-specific measurements, not just the CI loopback profile.

The manual Publish stable release workflow requires owner approval of both v1.0.0 publication and MIT licensing, checks successful push CI/schema runs for the exact main revision, creates the immutable tag, verifies independent tagged-module resolution, and only then publishes release notes. It never runs on push.
