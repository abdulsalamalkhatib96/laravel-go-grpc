# Compatibility

Development baseline (2026-12-15): Go 1.27.5, grpc-go v1.86.0, official Laravel module go.laravel.com v0.3.0. The core does not import Laravel. The Laravel adapter is experimental while upstream is pre-1.0. The minimum Go patch was raised and x/net pinned to v0.64.0 after the first vulnerability scan reported three standard library/dependency advisories. Dependencies and generated example sources were produced using GitHub-hosted CI, not fabricated locally.

The original core integration/race tests passed on Linux and macOS with Go 1.27 before the security patch. The official Laravel bootstrap probe passed; the updated adapter and full lock-file gates must be verified on the final commit. CI tests the patched minimum and the latest 1.27.x on Linux/macOS. No stable release or support for untested framework versions is claimed.

References:
- https://github.com/grpc/grpc-go/releases/tag/v1.86.0
- https://pkg.go.dev/go.laravel.com@v0.3.0
- https://laravel.com/go/docs/main/packages
