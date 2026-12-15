# Greeter schema

The versioned example schema defines all four RPC shapes and uses standard generated Go stubs. The Prepare reproducible sources workflow installs Buf v1.76.0, protoc-gen-go v1.36.12, and protoc-gen-go-grpc v1.6.2, lints and generates the schema. No generated file is accepted until the official generator produces it. Reflection is off by default. After generated files and runnable binaries are committed, grpcurl may be used with -import-path examples/greeter/proto -proto greeter/v1/greeter.proto.
