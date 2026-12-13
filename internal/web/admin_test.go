package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/admin"
	"github.com/ardeman/project-dahlunas-go/internal/payment"
	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func TestAdminRequiresSignInAndServesQueues(t *testing.T) {
	auth, err := admin.New("test-client", "owner@example.com", strings.Repeat("11", 32))
	if err != nil {
		t.Fatal(err)
	}
	store := &webStore{orders: map[string]shop.Order{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {
			ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Email: "buyer@example.com", State: "pending",
			Product: shop.Product{Slug: "coba-lagi-1", NameID: "Dukungan", NameEN: "Support", Price: 5000},
			Created: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		},
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb": {
			ID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", Email: "buyer@example.com", State: "settlement", Paid: true,
			Product: shop.Product{Slug: "coba-lagi-1", NameID: "Dukungan", NameEN: "Support", Price: 5000},
			Code:    "DL1.TEST", Created: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		},
	}}
	s := &shop.Service{
		Store: store, Gateways: map[string]payment.Gateway{payment.Midtrans: &webGateway{}},
		Products: shop.CobaLagi(), BaseURL: "https://shop.example",
	}
	h := Handler(Options{Shop: s, Admin: auth, Production: true, Support: "mail@ardeman.com"})

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin", nil))
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "/admin/login") {
		t.Fatal(w.Code, w.Header().Get("Location"))
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "accounts.google.com/gsi/client") || !strings.Contains(w.Body.String(), "test-client") {
		t.Fatal(w.Body.String())
	}

	session, err := auth.Session("owner@example.com")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/admin", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") || !strings.Contains(body, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb") || !strings.Contains(body, "noindex") {
		t.Fatal(w.Code, body)
	}

	req = httptest.NewRequest("GET", "/admin/orders/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "buyer@example.com") || !strings.Contains(w.Body.String(), "DL1.TEST") {
		t.Fatal(w.Body.String())
	}

	req = httptest.NewRequest("POST", "/admin/logout", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusSeeOther {
		t.Fatal(w.Code)
	}
	cleared := false
	for _, c := range w.Result().Cookies() {
		if c.Name == csrfCookie && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("logout did not clear session")
	}
}

func TestAdminSessionCookieRejectedAsCheckoutCSRF(t *testing.T) {
	auth, err := admin.New("test-client", "owner@example.com", strings.Repeat("22", 32))
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.Session("owner@example.com")
	if err != nil || len(session) == 64 {
		t.Fatal(session, err)
	}
	g := &webGateway{}
	s := &shop.Service{
		Store: &webStore{orders: map[string]shop.Order{}}, Gateways: map[string]payment.Gateway{payment.Midtrans: g},
		Products: shop.CobaLagi(), BaseURL: "https://shop.example",
	}
	h := Handler(Options{Shop: s, Admin: auth, ClientKey: "client", Production: true, Support: "mail@ardeman.com", RefundID: "r", RefundEN: "r"})
	req := httptest.NewRequest("POST", "/checkout", strings.NewReader("csrf="+session+"&accept=yes&email=buyer@example.com&product=coba-lagi-1"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://shop.example")
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code == 200 || w.Code == http.StatusSeeOther {
		t.Fatal("admin session accepted as checkout CSRF", w.Code, w.Body.String())
	}
}

func TestAdminAbsentWithoutConfig(t *testing.T) {
	s := &shop.Service{
		Store: &webStore{orders: map[string]shop.Order{}}, Gateways: map[string]payment.Gateway{payment.Midtrans: &webGateway{}},
		Products: shop.CobaLagi(), BaseURL: "https://shop.example",
	}
	h := Handler(Options{Shop: s, Production: true, Support: "mail@ardeman.com"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/login", nil))
	if w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
}
