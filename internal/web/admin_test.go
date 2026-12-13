package web

import (
	"context"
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
	store := &adminTestStore{&webStore{orders: map[string]shop.Order{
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
		"cccccccccccccccccccccccccccccccc": {
			ID: "cccccccccccccccccccccccccccccccc", Paid: true, EmailSent: true,
			Product: shop.Product{NameEN: "Completed order"},
			Created: time.Date(2026, 12, 2, 18, 0, 0, 0, time.UTC),
		},
	}}}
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
	for _, want := range []string{
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "noindex",
		"buyer@example.com", "Menunggu bayar", "Email tertunda", `id="queue-filter"`, "/static/admin.js",
		`class="tally"`,
	} {
		if w.Code != 200 || !strings.Contains(body, want) {
			t.Fatalf("missing %q\n%s", want, body)
		}
	}

	req = httptest.NewRequest("GET", "/admin?lang=en", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Awaiting payment") || !strings.Contains(w.Body.String(), "Email waiting") {
		t.Fatal(w.Body.String())
	}

	req = httptest.NewRequest("GET", "/admin/orders/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	orderBody := w.Body.String()
	for _, want := range []string{"buyer@example.com", "DL1.TEST", "Email tertunda", `data-copy="DL1.TEST"`, `class="track"`} {
		if w.Code != 200 || !strings.Contains(orderBody, want) {
			t.Fatalf("missing %q\n%s", want, orderBody)
		}
	}

	for _, path := range []string{"/admin/orders", "/admin/activations"} {
		w = httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("%s without session: %d", path, w.Code)
		}
	}
	req = httptest.NewRequest("GET", "/admin/orders?lang=en&from=2026-12-03&to=2026-12-03&status=paid&project=0", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" ||
		!strings.Contains(w.Body.String(), "/admin/orders/cccccccccccccccccccccccccccccccc?lang=en") ||
		strings.Contains(w.Body.String(), "buyer@example.com") {
		t.Fatal(w.Code, w.Body.String())
	}
	req = httptest.NewRequest("GET", "/admin/activations?notice=reset&lang=en", nil)
	req.AddCookie(&http.Cookie{Name: csrfCookie, Value: session})
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Activation move limit reset.") {
		t.Fatal(w.Code, w.Body.String())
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

type adminTestStore struct{ *webStore }

func (s *adminTestStore) Orders(context.Context) ([]shop.Order, error) {
	var orders []shop.Order
	for _, order := range s.orders {
		orders = append(orders, order)
	}
	return orders, nil
}
