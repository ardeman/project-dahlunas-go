// Package admin verifies Google sign-in and signed owner sessions for /admin.
package admin

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/mail"
	"strings"
	"sync"
	"time"
)

const (
	// SessionPrefix marks an admin __session cookie so checkout CSRF (64 hex) rejects it.
	SessionPrefix = "adm."
	sessionTTL    = 12 * time.Hour
	certsURL      = "https://www.googleapis.com/oauth2/v3/certs"
)

var (
	ErrUnauthorized = errors.New("admin: unauthorized")
	ErrConfig       = errors.New("admin: incomplete configuration")
)

// Auth holds the Google client ID, allowlisted emails, and session HMAC key.
type Auth struct {
	ClientID string
	Emails   map[string]struct{}
	Key      []byte
	HTTP     *http.Client
	now      func() time.Time

	mu     sync.Mutex
	keys   map[string]*rsa.PublicKey
	keysAt time.Time
}

// New builds Auth from the OAuth client ID, comma-separated emails, and 32+ byte
// hex session key. All three are required together.
func New(clientID, emails, sessionKeyHex string) (*Auth, error) {
	clientID = strings.TrimSpace(clientID)
	sessionKeyHex = strings.TrimSpace(sessionKeyHex)
	if clientID == "" || strings.TrimSpace(emails) == "" || sessionKeyHex == "" {
		return nil, ErrConfig
	}
	key, err := hex.DecodeString(sessionKeyHex)
	if err != nil || len(key) < 32 {
		return nil, errors.New("admin: DAHLUNAS_ADMIN_SESSION_KEY must be at least 32 bytes of hex")
	}
	allow := map[string]struct{}{}
	for _, part := range strings.Split(emails, ",") {
		addr := strings.TrimSpace(strings.ToLower(part))
		if addr == "" {
			continue
		}
		a, err := mail.ParseAddress(addr)
		if err != nil || a.Address != addr {
			return nil, fmt.Errorf("admin: invalid allowlist email %q", part)
		}
		allow[addr] = struct{}{}
	}
	if len(allow) == 0 {
		return nil, errors.New("admin: DAHLUNAS_ADMIN_EMAILS is empty")
	}
	return &Auth{
		ClientID: clientID,
		Emails:   allow,
		Key:      key,
		HTTP:     &http.Client{Timeout: 10 * time.Second},
		now:      func() time.Time { return time.Now().UTC() },
	}, nil
}

// Allowed reports whether email is on the allowlist (case-insensitive).
func (a *Auth) Allowed(email string) bool {
	_, ok := a.Emails[strings.ToLower(strings.TrimSpace(email))]
	return ok
}

// Session issues a signed cookie value for an allowlisted email.
func (a *Auth) Session(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !a.Allowed(email) {
		return "", ErrUnauthorized
	}
	exp := a.now().Add(sessionTTL).Unix()
	payload := email + "\n" + fmt.Sprintf("%d", exp)
	mac := hmac.New(sha256.New, a.Key)
	mac.Write([]byte(payload))
	sig := mac.Sum(nil)
	return SessionPrefix + b64([]byte(payload)) + "." + b64(sig), nil
}

// EmailFromSession returns the allowlisted email from a cookie value.
func (a *Auth) EmailFromSession(value string) (string, error) {
	rest, ok := strings.CutPrefix(value, SessionPrefix)
	if !ok {
		return "", ErrUnauthorized
	}
	encPayload, encSig, ok := strings.Cut(rest, ".")
	if !ok {
		return "", ErrUnauthorized
	}
	payload, err := unb64(encPayload)
	if err != nil {
		return "", ErrUnauthorized
	}
	sig, err := unb64(encSig)
	if err != nil {
		return "", ErrUnauthorized
	}
	mac := hmac.New(sha256.New, a.Key)
	mac.Write(payload)
	if subtle.ConstantTimeCompare(mac.Sum(nil), sig) != 1 {
		return "", ErrUnauthorized
	}
	email, expStr, ok := strings.Cut(string(payload), "\n")
	if !ok {
		return "", ErrUnauthorized
	}
	var exp int64
	if _, err := fmt.Sscanf(expStr, "%d", &exp); err != nil || exp <= 0 {
		return "", ErrUnauthorized
	}
	if a.now().Unix() > exp {
		return "", ErrUnauthorized
	}
	if !a.Allowed(email) {
		return "", ErrUnauthorized
	}
	return email, nil
}

// VerifyIDToken checks a Google ID token and returns its verified email.
func (a *Auth) VerifyIDToken(ctx context.Context, raw string) (string, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return "", ErrUnauthorized
	}
	headerJSON, err := unb64(parts[0])
	if err != nil {
		return "", ErrUnauthorized
	}
	payloadJSON, err := unb64(parts[1])
	if err != nil {
		return "", ErrUnauthorized
	}
	sig, err := unb64(parts[2])
	if err != nil {
		return "", ErrUnauthorized
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if json.Unmarshal(headerJSON, &header) != nil || header.Alg != "RS256" || header.Kid == "" {
		return "", ErrUnauthorized
	}
	key, err := a.publicKey(ctx, header.Kid)
	if err != nil {
		return "", ErrUnauthorized
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], sig) != nil {
		return "", ErrUnauthorized
	}
	var claims struct {
		Iss           string `json:"iss"`
		Aud           string `json:"aud"`
		Exp           int64  `json:"exp"`
		Email         string `json:"email"`
		EmailVerified bool   `json:"email_verified"`
	}
	if json.Unmarshal(payloadJSON, &claims) != nil {
		return "", ErrUnauthorized
	}
	if claims.Aud != a.ClientID {
		return "", ErrUnauthorized
	}
	if claims.Iss != "https://accounts.google.com" && claims.Iss != "accounts.google.com" {
		return "", ErrUnauthorized
	}
	if claims.Exp <= a.now().Unix() {
		return "", ErrUnauthorized
	}
	email := strings.ToLower(strings.TrimSpace(claims.Email))
	if !claims.EmailVerified || !a.Allowed(email) {
		return "", ErrUnauthorized
	}
	return email, nil
}

func (a *Auth) publicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if key, ok := a.keys[kid]; ok && a.now().Sub(a.keysAt) < time.Hour {
		return key, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, certsURL, nil)
	if err != nil {
		return nil, err
	}
	client := a.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, errors.New("admin: certs unavailable")
	}
	var doc struct {
		Keys []struct {
			Kid string `json:"kid"`
			Kty string `json:"kty"`
			N   string `json:"n"`
			E   string `json:"e"`
		} `json:"keys"`
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&doc) != nil {
		return nil, errors.New("admin: bad certs")
	}
	keys := map[string]*rsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "RSA" || k.Kid == "" {
			continue
		}
		nb, err := unb64(k.N)
		if err != nil {
			continue
		}
		eb, err := unb64(k.E)
		if err != nil {
			continue
		}
		e := 0
		for _, b := range eb {
			e = e<<8 | int(b)
		}
		if e == 0 {
			continue
		}
		keys[k.Kid] = &rsa.PublicKey{N: new(big.Int).SetBytes(nb), E: e}
	}
	a.keys, a.keysAt = keys, a.now()
	key, ok := keys[kid]
	if !ok {
		return nil, ErrUnauthorized
	}
	return key, nil
}

func b64(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func unb64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}
