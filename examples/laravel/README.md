# Official Laravel compatibility probe

This is an independent module pinned to go.laravel.com v0.3.0. Run: cd examples/laravel && go mod tidy && go test -v ./...

It checks the real framework's public Registrar.Services, ServicesOf and App.Context APIs, including deadlines and cancellation. This must pass before implementing or claiming a supported adapter. A Laravel HTTP request is never manufactured. Domain services should be passed explicitly into generated gRPC service constructors. No grpc:serve command or App.Context bridge is shipped in the core yet.
