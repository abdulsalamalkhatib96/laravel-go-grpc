# Greeter schema

The example schema defines all four RPC shapes. Official generated Go stubs and runnable Greeter binaries are not committed yet because protoc and Go dependencies were unavailable in the authoring environment. The transport tests use grpc-go's official generated interop services; the basic example uses the standard generated health service. Do not treat this schema alone as a completed Greeter example. Reflection is off by default; after generating and implementing Greeter, use grpcurl with -import-path examples/greeter/proto -proto greeter.proto.
