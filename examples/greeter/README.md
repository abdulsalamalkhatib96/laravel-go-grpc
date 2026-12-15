# Greeter example

The versioned schema implements unary, server-streaming, client-streaming and bidirectional RPCs using checked-in, officially generated Go stubs. Start the local loopback server and client in separate terminals from the repository root:

    go run ./examples/greeter/server
    go run ./examples/greeter/client

Reflection is disabled. A reflection-free local smoke test uses the explicit schema:

    grpcurl -plaintext -import-path examples/greeter/proto -proto greeter/v1/greeter.proto -d '{"name":"Laravel"}' 127.0.0.1:50051 greeter.v1.GreeterService/Hello

The Example schema workflow pins Buf v1.76.0, protoc-gen-go v1.36.12 and protoc-gen-go-grpc v1.6.2; it checks lint, generated source reproducibility and breaking changes against PR bases. See examples/deployment for a real mTLS example. Do not expose this plaintext demonstration on a public interface.
