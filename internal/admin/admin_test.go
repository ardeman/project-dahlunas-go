package admin

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNewRequiresCompleteConfig(t *testing.T) {
	key := strings.Repeat("ab", 32)
	if _, err := New("", "a@example.com", key); err != ErrConfig {
		t.Fatal(err)
	}
	if _, err := New("client", "", key); err != ErrConfig {
		t.Fatal(err)
	}
	if _, err := New("client", "a@example.com", "short"); err == nil {
		t.Fatal("accepted short session key")
	}
	if _, err := New("client", "not-an-email", key); err == nil {
		t.Fatal("accepted bad email")
	}
}

func TestSessionRoundTripAndAllowlist(t *testing.T) {
	a, err := New("client.example", "Owner@Example.com, other@example.com", strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return fixed }
	value, err := a.Session("owner@example.com")
	if err != nil || !strings.HasPrefix(value, SessionPrefix) {
		t.Fatal(value, err)
	}
	email, err := a.EmailFromSession(value)
	if err != nil || email != "owner@example.com" {
		t.Fatal(email, err)
	}
	if _, err := a.Session("stranger@example.com"); err != ErrUnauthorized {
		t.Fatal(err)
	}
	if _, err := a.EmailFromSession("deadbeef"); err != ErrUnauthorized {
		t.Fatal("csrf-like cookie accepted", err)
	}
	tampered := value[:len(value)-2] + "aa"
	if _, err := a.EmailFromSession(tampered); err != ErrUnauthorized {
		t.Fatal("tampered session accepted")
	}
	a.now = func() time.Time { return fixed.Add(13 * time.Hour) }
	if _, err := a.EmailFromSession(value); err != ErrUnauthorized {
		t.Fatal("expired session accepted")
	}
}

func TestVerifyIDToken(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	a, err := New("test-client", "admin@example.com", strings.Repeat("ef", 32))
	if err != nil {
		t.Fatal(err)
	}
	fixed := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return fixed }
	a.keys = map[string]*rsa.PublicKey{"test": &priv.PublicKey}
	a.keysAt = fixed

	token := signIDToken(t, priv, "test", map[string]any{
		"iss": "https://accounts.google.com", "aud": "test-client",
		"exp": fixed.Add(time.Hour).Unix(), "email": "admin@example.com", "email_verified": true,
	})
	email, err := a.VerifyIDToken(context.Background(), token)
	if err != nil || email != "admin@example.com" {
		t.Fatal(email, err)
	}

	badAud := signIDToken(t, priv, "test", map[string]any{
		"iss": "https://accounts.google.com", "aud": "other",
		"exp": fixed.Add(time.Hour).Unix(), "email": "admin@example.com", "email_verified": true,
	})
	if _, err := a.VerifyIDToken(context.Background(), badAud); err != ErrUnauthorized {
		t.Fatal("wrong aud accepted", err)
	}
	unverified := signIDToken(t, priv, "test", map[string]any{
		"iss": "https://accounts.google.com", "aud": "test-client",
		"exp": fixed.Add(time.Hour).Unix(), "email": "admin@example.com", "email_verified": false,
	})
	if _, err := a.VerifyIDToken(context.Background(), unverified); err != ErrUnauthorized {
		t.Fatal("unverified email accepted", err)
	}
	stranger := signIDToken(t, priv, "test", map[string]any{
		"iss": "https://accounts.google.com", "aud": "test-client",
		"exp": fixed.Add(time.Hour).Unix(), "email": "nope@example.com", "email_verified": true,
	})
	if _, err := a.VerifyIDToken(context.Background(), stranger); err != ErrUnauthorized {
		t.Fatal("non-allowlisted email accepted", err)
	}
}

func signIDToken(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	header, _ := json.Marshal(map[string]string{"alg": "RS256", "kid": kid})
	payload, _ := json.Marshal(claims)
	h := base64.RawURLEncoding.EncodeToString(header)
	p := base64.RawURLEncoding.EncodeToString(payload)
	sum := sha256.Sum256([]byte(h + "." + p))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return h + "." + p + "." + base64.RawURLEncoding.EncodeToString(sig)
}
