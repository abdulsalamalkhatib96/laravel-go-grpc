package auth

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/url"
	"testing"
	"time"

	kit "github.com/abdulsalamalkhatib96/laravel-go-grpc/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
)

func TestBearer(t *testing.T) {
	auth, err := Bearer(func(_ context.Context, token string) (kit.Principal, error) {
		if token != "fixture" {
			t.Fatal("malformed credential reached verifier")
		}
		return kit.Principal{ID: "client", ExpiresAt: time.Now().Add(time.Minute)}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range [][]string{nil, {"Bearer "}, {"Basic fixture"}, {"Bearer x y"}, {"Bearer fixture", "Bearer fixture"}} {
		if _, err := auth(metadata.NewIncomingContext(context.Background(), metadata.MD{"authorization": values})); err == nil {
			t.Fatal("invalid bearer accepted")
		}
	}
	p, err := auth(metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer fixture")))
	if err != nil || p.ID != "client" {
		t.Fatalf("valid bearer rejected: %v", err)
	}
}

func TestVerifiedURI(t *testing.T) {
	auth, err := MTLSURI(map[string]string{"spiffe://example.test/client": "client"})
	if err != nil {
		t.Fatal(err)
	}
	uri, _ := url.Parse("spiffe://example.test/client")
	leaf := &x509.Certificate{Raw: []byte{1}, URIs: []*url.URL{uri}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Minute)}
	state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}
	contextFor := func(s tls.ConnectionState) context.Context {
		return peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: s}})
	}
	if _, err := auth(contextFor(state)); err == nil {
		t.Fatal("unverified certificate accepted")
	}
	state.VerifiedChains = [][]*x509.Certificate{{leaf}}
	p, err := auth(contextFor(state))
	if err != nil || p.ID != "client" {
		t.Fatalf("verified URI: %v", err)
	}
	leaf.NotAfter = time.Now().Add(-time.Second)
	if _, err := auth(contextFor(state)); err == nil {
		t.Fatal("expired certificate accepted")
	}
}
