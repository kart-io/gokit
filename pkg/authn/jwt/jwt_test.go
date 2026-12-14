package jwt

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type memStore struct {
	items map[string]time.Duration
}

func newMemStore() *memStore {
	return &memStore{items: make(map[string]time.Duration)}
}

func (m *memStore) Set(_ context.Context, key string, exp time.Duration) error {
	m.items[key] = exp
	return nil
}

func (m *memStore) Delete(_ context.Context, key string) (bool, error) {
	_, ok := m.items[key]
	delete(m.items, key)
	return ok, nil
}

func (m *memStore) Check(_ context.Context, key string) (bool, error) {
	_, ok := m.items[key]
	return ok, nil
}

func (m *memStore) Close() error { return nil }

func TestJWTAuth_NoDefaultKey(t *testing.T) {
	auth := New(nil)
	if _, err := auth.Sign(context.Background(), "user-1"); err == nil {
		t.Fatal("expected Sign to fail when no signing key is configured")
	}

	// Forged token with legacy default key must be rejected.
	forged, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &jwt.RegisteredClaims{
		Subject:   "admin",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString([]byte("onex(#)666"))
	if err != nil {
		t.Fatalf("sign forged token: %v", err)
	}
	if _, err := auth.ParseClaims(context.Background(), forged); err == nil {
		t.Fatal("forged token signed with legacy default key must be rejected")
	}
}

func TestJWTAuth_SignParseIssuerAndRevokeHashed(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	store := newMemStore()
	auth := New(store,
		WithSigningKey(key),
		WithSigningMethod(jwt.SigningMethodHS256),
		WithIssuer("gokit-auth"),
		WithExpired(time.Hour),
	)

	tok, err := auth.Sign(context.Background(), "user-42")
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	claims, err := auth.ParseClaims(context.Background(), tok.GetToken())
	if err != nil {
		t.Fatalf("ParseClaims() error = %v", err)
	}
	if claims.Subject != "user-42" || claims.Issuer != "gokit-auth" || claims.ID == "" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	// Wrong issuer must be rejected.
	otherIssuer := New(nil, WithSigningKey(key), WithIssuer("other-issuer"))
	if _, err := otherIssuer.ParseClaims(context.Background(), tok.GetToken()); err == nil {
		t.Fatal("expected token with mismatched issuer to be rejected")
	}

	// Destroy must store SHA-256 hash instead of plaintext token and block subsequent use.
	if err := auth.Destroy(context.Background(), tok.GetToken()); err != nil {
		t.Fatalf("Destroy() error = %v", err)
	}
	if _, exists := store.items[tok.GetToken()]; exists {
		t.Fatal("plaintext JWT must not be stored in revocation store")
	}
	if len(store.items) != 1 {
		t.Fatalf("expected 1 hashed entry in store, got %d", len(store.items))
	}
	if _, err := auth.ParseClaims(context.Background(), tok.GetToken()); err == nil {
		t.Fatal("revoked token must be rejected")
	}
}

func TestJWTAuth_RejectAlgNoneAndWrongAlg(t *testing.T) {
	key := []byte("0123456789abcdef0123456789abcdef")
	auth := New(nil, WithSigningKey(key), WithSigningMethod(jwt.SigningMethodHS256))

	noneToken, err := jwt.NewWithClaims(jwt.SigningMethodNone, &jwt.RegisteredClaims{
		Subject:   "admin",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatalf("sign none token: %v", err)
	}
	if _, err := auth.ParseClaims(context.Background(), noneToken); err == nil {
		t.Fatal("alg=none token must be rejected")
	}

	// HS512 token must be rejected when HS256 is configured.
	hs512Token, err := jwt.NewWithClaims(jwt.SigningMethodHS512, &jwt.RegisteredClaims{
		Subject:   "admin",
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(key)
	if err != nil {
		t.Fatalf("sign hs512 token: %v", err)
	}
	if _, err := auth.ParseClaims(context.Background(), hs512Token); err == nil {
		t.Fatal("HS512 token must be rejected when HS256 is configured")
	}

	// Token without exp must be rejected.
	noExp, err := jwt.NewWithClaims(jwt.SigningMethodHS256, &jwt.RegisteredClaims{
		Subject: "admin",
	}).SignedString(key)
	if err != nil {
		t.Fatalf("sign no-exp token: %v", err)
	}
	if _, err := auth.ParseClaims(context.Background(), noExp); err == nil {
		t.Fatal("token without exp claim must be rejected")
	}
	_ = strings.TrimSpace(noExp)
}
