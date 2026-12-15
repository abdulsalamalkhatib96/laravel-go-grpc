#!/usr/bin/env bash
# Run from repository root. Test-only certificates; no key material logged.
set -euo pipefail
umask 077
tmp="$(mktemp -d)"
server=""
cleanup() {
  if [[ -n "$server" ]]; then kill "$server" 2>/dev/null || true; wait "$server" || true; fi
  rm -rf "$tmp"
}
trap cleanup EXIT
go build -o "$tmp/server" ./examples/deployment/server
go build -o "$tmp/client" ./examples/deployment/client
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=fixture-ca -keyout "$tmp/ca.key" -out "$tmp/ca.pem" >/dev/null 2>&1
issue() {
  local name="$1" extension="$2"
  openssl req -new -newkey rsa:2048 -nodes -subj "/CN=$name" -keyout "$tmp/$name.key" -out "$tmp/$name.csr" >/dev/null 2>&1
  printf '%s\n' "$extension" > "$tmp/$name.ext"
  openssl x509 -req -in "$tmp/$name.csr" -CA "$tmp/ca.pem" -CAkey "$tmp/ca.key" -CAcreateserial -days 1 -extfile "$tmp/$name.ext" -out "$tmp/$name.pem" >/dev/null 2>&1
}
issue server $'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature,keyEncipherment\nextendedKeyUsage=serverAuth\nsubjectAltName=IP:127.0.0.1'
issue application $'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=clientAuth\nsubjectAltName=URI:spiffe://example.test/application'
issue probe $'basicConstraints=CA:FALSE\nkeyUsage=digitalSignature\nextendedKeyUsage=clientAuth\nsubjectAltName=URI:spiffe://example.test/probe'
export GRPC_CA_FILE="$tmp/ca.pem" GRPC_TLS_MODE=mtls GRPC_ADDRESS=127.0.0.1:50151 GRPC_TARGET=127.0.0.1:50151
export GRPC_CLIENT_URI=spiffe://example.test/application GRPC_PROBE_URI=spiffe://example.test/probe
GRPC_CERT_FILE="$tmp/server.pem" GRPC_KEY_FILE="$tmp/server.key" "$tmp/server" &
server=$!
client() {
  local identity="$1"
  shift
  GRPC_CERT_FILE="$tmp/$identity.pem" GRPC_KEY_FILE="$tmp/$identity.key" "$tmp/client" "$@"
}
client probe
client probe -service grpc.liveness
client application -hello
if client probe -hello; then echo "probe was authorized for application RPC" >&2; exit 1; fi
echo "DEPLOYMENT_SMOKE mTLS health and separate method authorization passed"
