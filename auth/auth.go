// Package auth supplies strict authentication adapters, not a JWT implementation.
package auth

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

// Bearer delegates cryptographic verification to the application's trusted
// verifier. It rejects duplicate, missing, malformed and oversized credentials.
func Bearer(verify func(context.Context, string) (kit.Principal, error)) (func(context.Context) (kit.Principal, error), error) {
	if verify == nil {
		return nil, errors.New("bearer verifier required")
	}
	return func(ctx context.Context) (kit.Principal, error) {
		md, _ := metadata.FromIncomingContext(ctx)
		values := md.Get("authorization")
		if len(values) != 1 || len(values[0]) > 8192 {
			return kit.Principal{}, errors.New("invalid credentials")
		}
		scheme, token, ok := strings.Cut(values[0], " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || !validToken(token) {
			return kit.Principal{}, errors.New("invalid credentials")
		}
		p, err := verify(ctx, token)
		if err != nil || p.ID == "" || p.ExpiresAt.IsZero() || !time.Now().Before(p.ExpiresAt) {
			return kit.Principal{}, errors.New("invalid credentials")
		}
		return p, nil
	}, nil
}

func validToken(token string) bool {
	if token == "" || token[0] == '=' {
		return false
	}
	padding := false
	for _, c := range token {
		if c == '=' {
			padding = true
			continue
		}
		if padding || !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-._~+/", c)) {
			return false
		}
	}
	return true
}

// MTLSURI binds a verified certificate URI SAN to an explicitly approved
// service identity. CN and unverified peer certificates are never trusted.
func MTLSURI(identities map[string]string) (func(context.Context) (kit.Principal, error), error) {
	if len(identities) == 0 {
		return nil, errors.New("mTLS URI allowlist required")
	}
	allowed := make(map[string]string, len(identities))
	for raw, id := range identities {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.Fragment != "" || u.RawQuery != "" || id == "" || len(id) > 256 {
			return nil, errors.New("invalid mTLS URI identity")
		}
		allowed[raw] = id
	}
	return func(ctx context.Context) (kit.Principal, error) {
		p, ok := peer.FromContext(ctx)
		if !ok || p == nil {
			return kit.Principal{}, errors.New("verified client certificate required")
		}
		tls, ok := p.AuthInfo.(credentials.TLSInfo)
		if !ok || len(tls.State.VerifiedChains) == 0 || len(tls.State.PeerCertificates) == 0 {
			return kit.Principal{}, errors.New("verified client certificate required")
		}
		leaf := tls.State.PeerCertificates[0]
		if len(tls.State.VerifiedChains[0]) == 0 || !leaf.Equal(tls.State.VerifiedChains[0][0]) ||
			time.Now().Before(leaf.NotBefore) || !time.Now().Before(leaf.NotAfter) {
			return kit.Principal{}, errors.New("invalid client certificate")
		}
		id := ""
		for _, uri := range leaf.URIs {
			if candidate, ok := allowed[uri.String()]; ok {
				if id != "" && candidate != id {
					return kit.Principal{}, errors.New("ambiguous client identity")
				}
				id = candidate
			}
		}
		if id == "" {
			return kit.Principal{}, errors.New("client identity not allowed")
		}
		expiry := leaf.NotAfter
		for _, cert := range tls.State.VerifiedChains[0] {
			if cert.NotAfter.Before(expiry) {
				expiry = cert.NotAfter
			}
		}
		if !time.Now().Before(expiry) {
			return kit.Principal{}, errors.New("expired certificate chain")
		}
		return kit.Principal{ID: id, ExpiresAt: expiry}, nil
	}, nil
}
