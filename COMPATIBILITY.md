# Compatibility

Development baseline (2026-12-15): Go 1.27, grpc-go v1.86.0 (upstream release published Dec 11), official Laravel module go.laravel.com v0.3.0 (published Dec 8). The core deliberately does not import Laravel. A separate adapter must be compiled against the tagged framework before being declared supported.

References:
- https://github.com/grpc/grpc-go/releases/tag/v1.86.0
- https://pkg.go.dev/go.laravel.com/config@v0.3.0
- https://laravel.com/go/docs/main/packages

No version is yet validated. The authoring environment has Go 1.23.2 and cannot resolve GitHub or the Go module proxy. Module checksums, integration execution, race and vulnerability results are pending; do not deploy this development branch as a verified production release.
