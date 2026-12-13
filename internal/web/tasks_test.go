package web

import (
	"context"
	"crypto/ed25519"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/admin"
	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func TestDeliverySweepRequiresToken(t *testing.T) {
	store := &webStore{orders: map[string]shop.Order{}}
	m := &webMail{}
	s := &shop.Service{Store: store, Mailer: m, SigningKey: func(uint16, uint8) (ed25519.PrivateKey, error) { return nil, nil }}
	id := strings.Repeat("a", 32)
	store.Create(context.Background(), shop.Order{ID: id, Paid: true, Code: "DL1-TEST"})
	token := strings.Repeat("t", 32)
	h := Handler(Options{Shop: s, TaskToken: token})
	for _, auth := range []string{"", "Bearer wrong", token} {
		r := httptest.NewRequest("POST", "/tasks/deliveries", nil)
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 401 || m.calls != 0 {
			t.Fatal("unauthorized sweep", auth, w.Code)
		}
	}
	r := httptest.NewRequest("POST", "/tasks/deliveries", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || m.calls != 1 || !strings.Contains(w.Body.String(), `"delivered":1`) || !store.orders[id].EmailSent {
		t.Fatal(w.Code, w.Body.String(), m.calls)
	}
	// Without a configured token the route does not exist.
	w = httptest.NewRecorder()
	Handler(Options{Shop: s}).ServeHTTP(w, r)
	if w.Code != 404 && w.Code != 405 {
		t.Fatal("sweep served without a token", w.Code)
	}
}

type reportStore struct {
	*webStore
	rows []shop.Order
}

func (s reportStore) DailyReport(_ context.Context, day string, build func([]shop.Order) string) (string, error) {
	return build(s.rows), nil
}

type reportMail struct {
	webMail
	messages map[string]string
}

func (m *reportMail) SendText(_ context.Context, to, subject, body, key string) error {
	m.messages[key] = to + subject + body
	return nil
}
func TestDailyReport(t *testing.T) {
	start := time.Date(2026, 12, 11, 17, 0, 0, 0, time.UTC)
	now := start.Add(32 * time.Hour)
	p := shop.Product{NameID: "Bedug", Slug: "bedug", Price: 5000}
	store := &reportStore{webStore: &webStore{}, rows: []shop.Order{
		{Paid: true, PaidAt: start.Add(-time.Second), Product: p},
		{Paid: true, PaidAt: start.Add(24 * time.Hour), Product: p},
		{PaidAt: start, Product: p},
	}}
	m := &reportMail{messages: map[string]string{}}
	c := Options{Production: true, Admin: &admin.Auth{Emails: map[string]struct{}{"a@example.org": {}, "b@example.org": {}}}, TaskToken: "secret", Shop: &shop.Service{Store: store, Mailer: m, BaseURL: "https://example.org"}}
	w := httptest.NewRecorder()
	Handler(c).ServeHTTP(w, httptest.NewRequest("POST", "/tasks/daily", nil))
	if w.Code != 401 {
		t.Fatalf("status %d", w.Code)
	}
	run := func() {
		if err := sendDaily(t.Context(), c, now); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if len(m.messages) != 0 {
		t.Fatal("sent empty report")
	}
	store.rows = append(store.rows, shop.Order{Paid: true, PaidAt: start, Created: start.Add(-time.Hour), Product: p, ID: "pending-id", Method: "qris", Email: "private@example.org"}, shop.Order{Paid: true, EmailFirstAttempt: start.Add(23 * time.Hour), Product: p, EmailSent: true})
	run()
	run()
	if len(m.messages) != 2 {
		t.Fatal("expected one key per admin")
	}
	for _, msg := range m.messages {
		for _, want := range []string{"2026-12-12 WIB", "Rp 10.000", "Bedug", "qris", "pending-id", "https://example.org/admin"} {
			if !strings.Contains(msg, want) {
				t.Errorf("missing %s in %s", want, msg)
			}
		}
		if strings.Contains(msg, "private") {
			t.Error("buyer data leaked")
		}
	}
}
