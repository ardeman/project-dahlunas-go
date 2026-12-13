package zeny

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/payment"
)

func TestIDRAmountFormat(t *testing.T) {
	m, err := idrAmount(5000)
	if err != nil || m.Value != "5000.00" || m.Currency != "IDR" {
		t.Fatal(m, err)
	}
	if _, err := idrAmount(0); err == nil {
		t.Fatal("accepted zero")
	}
	n, err := parseIDR(money{Value: "19000.00", Currency: "IDR"})
	if err != nil || n != 19000 {
		t.Fatal(n, err)
	}
}

func TestCreatePaymentLink(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("Idempotency-Key")
		if r.Header.Get("Authorization") != "Bearer sk_test" || r.URL.Path != "/api/merchant/v1/payment-links" {
			t.Fatal(r.Header.Get("Authorization"), r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"id": "pl_abc", "object": "payment_link", "status": "active", "reference": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"description": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "maxPayments": 1,
			"amount": map[string]string{"value": "5000.00", "currency": "IDR"},
			"url":    "https://pay.example/pl_abc",
		})
	}))
	defer srv.Close()
	c, err := New("sk_test", "https://unused.example", "whsec_test", false)
	if err != nil {
		t.Fatal(err)
	}
	c.base = srv.URL
	c.http = srv.Client()
	s, err := c.Create(context.Background(), payment.Checkout{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Name: "Code", Amount: 5000, Currency: "IDR", FinishURL: "https://shop.example/orders/x"})
	if err != nil || s.URL != "https://pay.example/pl_abc" || s.ProviderID != "pl_abc" || gotKey != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-link" {
		t.Fatal(s, err, gotKey)
	}
}

func TestNotificationSignatureAndPaid(t *testing.T) {
	secret := "whsec_test"
	c, err := New("sk_test", "https://api.example", secret, false)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{
		"id": "evt_1", "type": "payment.paid", "mode": "test",
		"data": map[string]any{"object": map[string]any{
			"id": "pay_1", "object": "payment", "status": "paid", "paymentLink": "pl_abc",
			"paymentLinkReference": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"amount":               map[string]string{"value": "5000.00", "currency": "IDR"},
			"amountReceived":       map[string]string{"value": "5000.00", "currency": "IDR"},
			"latestAttempt":        map[string]string{"instrument": "QRIS"},
		}},
	})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	sig := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	status, err := c.Notification(context.Background(), body, ts+"\t"+sig)
	if err != nil || !status.Paid || status.ID != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || status.ProviderID != "pl_abc" || status.Method != "QRIS" {
		t.Fatal(status, err)
	}
	if _, err := c.Notification(context.Background(), body, ts+"\tsha256=deadbeef"); err != payment.ErrSignature {
		t.Fatal(err)
	}
	testBody := []byte(`{"id":"evt_t","type":"webhook.test","mode":"test","data":{"object":{}}}`)
	mac = hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(testBody)
	if _, err := c.Notification(context.Background(), testBody, ts+"\tsha256="+hex.EncodeToString(mac.Sum(nil))); err != payment.ErrIgnored {
		t.Fatal(err)
	}
}

func TestCheckPaidLink(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/pl_abc") {
			t.Fatal(r.URL.Path)
		}
		json.NewEncoder(w).Encode(map[string]any{
			"id": "pl_abc", "object": "payment_link", "reference": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"amount": map[string]string{"value": "5000.00", "currency": "IDR"}, "paidCount": 1,
		})
	}))
	defer srv.Close()
	c, _ := New("sk_test", "https://unused.example", "whsec", false)
	c.base, c.http = srv.URL, srv.Client()
	status, err := c.Check(context.Background(), "pl_abc")
	if err != nil || !status.Paid || status.ID != "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" {
		t.Fatal(status, err)
	}
	if _, err := c.Check(context.Background(), "pay_not_a_link"); err != payment.ErrNoTransaction {
		t.Fatal(err)
	}
}

func TestNewRequiresHTTPSBase(t *testing.T) {
	if _, err := New("sk", "http://api.example", "whsec", false); err == nil {
		t.Fatal("accepted http base")
	}
}
