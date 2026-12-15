# Troubleshooting

- Unavailable: verify transport TLS, DNS and application readiness. Dial is lazy; WaitReady checks transport, not the health service.
- Unauthenticated: verify credential expiry and the configured authentication policy.
- InvalidArgument on a stream: provide a real caller deadline within MaxStreamDuration.
- ResourceExhausted: review message limits and global concurrency budget; do not blindly increase limits.
- Shutdown: set orchestrator termination grace longer than GracePeriod; ensure handlers honor cancellation.
- Deploy on an HTTP/2-capable proxy with ALPN h2 and gRPC health checks. Plaintext h2c is local development only. Use appropriate ingress stream timeouts and application-owned client channel reuse.
