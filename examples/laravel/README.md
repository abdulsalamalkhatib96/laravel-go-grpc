# Official Laravel integration

The pinned framework v0.3.0 bootstrap probe and adapter integration tests use the real Registrar.Services, ServicesOf and App.Context APIs. Run go test ./laravel ./examples/laravel from the repository root. The runnable example uses actual framework bootstrap and constructor injection:

    go run ./examples/laravel/app
    # in another terminal
    go run ./examples/greeter/client

The server is loopback-only. No listener is started by package registration. The application owns its dependencies, listener, signals and shutdown. Keep the Laravel App alive until draining completes. The Laravel adapter remains experimental while the upstream framework is pre-1.0.
