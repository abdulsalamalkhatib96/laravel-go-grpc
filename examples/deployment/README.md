# mTLS deployment example

Build with Go 1.27.5 or later. Run the real local mTLS smoke test from the repository root:

    bash examples/deployment/smoke.sh

It generates ephemeral certificates, starts the server binary and verifies authenticated readiness, liveness, Greeter RPC access and that the probe cannot call application RPCs. It deletes the fixture keys on exit.

Production configuration:

- GRPC_ADDRESS=0.0.0.0:50051, GRPC_TLS_MODE=mtls, GRPC_REFLECTION=false
- GRPC_CERT_FILE, GRPC_KEY_FILE and GRPC_CA_FILE point to mounted, restricted certificate files.
- GRPC_CLIENT_URI and GRPC_PROBE_URI are distinct verified URI SAN values issued by your PKI.
- Configure the exec probe binary with its own client certificate/key, the server CA and GRPC_TARGET. If dialing loopback, the server certificate must match that IP or the explicitly configured GRPC_SERVER_NAME.
- Use /client for readiness and /client -service grpc.liveness for liveness. The probe identity is authorized only for the health Check RPC.
- Build the sample image from the repository root: docker build -f examples/deployment/Dockerfile -t laravel-go-grpc-example:local . Use a reviewed immutable image digest in deployment. The sample image is non-root and contains only the static server/client binaries; the trust bundle is supplied by the deployment.
- Set termination grace above the configured gRPC drain period. See docs/operations.md for ingress, certificate rotation, and cancellation requirements.

This example is not an automated deployment and does not provision certificates, clusters, or cloud resources.
