# Contributing

Use idiomatic Go, gofmt, go vet ./..., go test ./..., go test -race ./..., go mod tidy -diff and govulncheck ./.... Changes to TLS, lifecycle, authentication and deadlines require real transport tests. Keep application protocol definitions out of the library. Never tag an unverified build or silently introduce an unofficial framework fork.
