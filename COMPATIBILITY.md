# Compatibility

v1.0.0 baseline (2026-12-15): Go 1.27.5, grpc-go v1.86.0, official Laravel module go.laravel.com v0.3.0. The core does not import Laravel. The Laravel adapter is experimental while upstream is pre-1.0. The minimum Go patch was raised and x/net pinned to v0.64.0 after the first vulnerability scan reported three standard library/dependency advisories. Dependencies and generated example sources were produced using GitHub-hosted CI, not fabricated locally.

The original core integration/race tests passed on Linux and macOS with Go 1.27 before the security patch. The official Laravel bootstrap, unary/stream adapter tests and lock-file gates passed on the release-candidate revision. The release workflow requires green CI on the exact published revision. CI tests the patched minimum and the latest 1.27.x on Linux/macOS. The independent core is the stable v1 API; the adapter remains experimental and support is not claimed for untested framework versions.

References:
- https://github.com/grpc/grpc-go/releases/tag/v1.86.0
- https://pkg.go.dev/go.laravel.com@v0.3.0
- https://laravel.com/go/docs/main/packages
