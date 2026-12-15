# Security policy

## Supported versions

Security fixes target the latest stable v1.x core release. The experimental Laravel adapter is tested only against the framework version listed in COMPATIBILITY.md; its API may change while upstream is pre-1.0. Use a maintained Go patch version and current dependency updates.

## Reporting

Report suspected vulnerabilities privately using GitHub's private vulnerability reporting when enabled, or contact the repository owner through GitHub without disclosing exploit details publicly. Do not post credentials, personal data or exploitable proofs of concept in issues.

Network use requires TLS and application authentication/authorization; plaintext is explicitly restricted to local loopback. Never log payloads or secret material. See docs/operations.md for deployment and credential rotation. CI runs govulncheck and transport security tests; passing tests do not guarantee absence of vulnerabilities.
