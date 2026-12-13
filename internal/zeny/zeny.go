// Package zeny implements hosted payment-link checkout and signed webhooks.
package zeny

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/payment"
)

var orderID = regexp.MustCompile(`^[a-f0-9]{32}$`)
var linkID = regexp.MustCompile(`^pl_[A-Za-z0-9_-]+$`)

type Client struct {
	key, base, secret string
	production        bool
	http              *http.Client
}

func New(key, base, secret string, production bool) (*Client, error) {
	key, base, secret = strings.TrimSpace(key), strings.TrimRight(strings.TrimSpace(base), "/"), strings.TrimSpace(secret)
	if key == "" || secret == "" {
		return nil, errors.New("zeny: API secret key and webhook secret required")
	}
	if base == "" {
		return nil, errors.New("zeny: API base URL required")
	}
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
		return nil, errors.New("zeny: API base URL must be an HTTPS origin")
	}
	return &Client{key: key, base: base, secret: secret, production: production, http: &http.Client{Timeout: 15 * time.Second}}, nil
}

func (c *Client) request(ctx context.Context, method, path, idempotency string, body any, result any) error {
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return errors.New("zeny: request failed")
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if idempotency != "" {
		req.Header.Set("Idempotency-Key", idempotency)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New("zeny: unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return payment.ErrNoTransaction
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errors.New("zeny: API rejected request")
	}
	if result == nil {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(result) != nil {
		return errors.New("zeny: invalid response")
	}
	return nil
}

type money struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

func idrAmount(n int64) (money, error) {
	if n <= 0 {
		return money{}, errors.New("zeny: invalid amount")
	}
	return money{Value: strconv.FormatInt(n, 10) + ".00", Currency: "IDR"}, nil
}

func parseIDR(m money) (int64, error) {
	if m.Currency != "IDR" {
		return 0, errors.New("zeny: invalid currency")
	}
	whole, fraction, _ := strings.Cut(m.Value, ".")
	if fraction != "" && fraction != "00" {
		return 0, errors.New("zeny: fractional rupiah")
	}
	n, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || n <= 0 {
		return 0, errors.New("zeny: invalid amount")
	}
	return n, nil
}

type paymentLink struct {
	ID          string `json:"id"`
	Object      string `json:"object"`
	Name        string `json:"name"`
	Reference   string `json:"reference"`
	Description string `json:"description"`
	Amount      money  `json:"amount"`
	Status      string `json:"status"`
	URL         string `json:"url"`
	PaidCount   int    `json:"paidCount"`
	MaxPayments int    `json:"maxPayments"`
}

func (c *Client) Create(ctx context.Context, o payment.Checkout) (payment.Session, error) {
	if o.Currency != "IDR" || !orderID.MatchString(o.ID) || strings.TrimSpace(o.Name) == "" || strings.TrimSpace(o.FinishURL) == "" {
		return payment.Session{}, errors.New("zeny: invalid checkout")
	}
	amount, err := idrAmount(o.Amount)
	if err != nil {
		return payment.Session{}, err
	}
	body := map[string]any{
		"name":               trimName(o.Name),
		"reference":          o.ID,
		"description":        o.ID,
		"amount":             amount,
		"maxPayments":        1,
		"successRedirectUrl": o.FinishURL,
		"expiredRedirectUrl": o.FinishURL,
	}
	var link paymentLink
	if err := c.request(ctx, http.MethodPost, "/api/merchant/v1/payment-links", o.ID+"-link", body, &link); err != nil {
		return payment.Session{}, err
	}
	if link.Object != "payment_link" || !linkID.MatchString(link.ID) || link.Status != "active" || link.Reference != o.ID || link.MaxPayments != 1 {
		return payment.Session{}, errors.New("zeny: payment link mismatch")
	}
	amountOut, err := parseIDR(link.Amount)
	if err != nil || amountOut != o.Amount {
		return payment.Session{}, errors.New("zeny: payment link amount mismatch")
	}
	u, err := url.Parse(link.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return payment.Session{}, errors.New("zeny: invalid checkout URL")
	}
	return payment.Session{URL: link.URL, ProviderID: link.ID}, nil
}

func trimName(name string) string {
	name = strings.TrimSpace(name)
	if len(name) > 120 {
		return name[:120]
	}
	return name
}

// Notification verifies Zeny's webhook. signature is "timestamp\tsignature"
// from the Webhook-Timestamp and Webhook-Signature headers.
func (c *Client) Notification(ctx context.Context, data []byte, signature string) (payment.Status, error) {
	timestamp, header, ok := strings.Cut(signature, "\t")
	if !ok || timestamp == "" || header == "" || !c.verify(data, timestamp, header) {
		return payment.Status{}, payment.ErrSignature
	}
	var event struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Mode string `json:"mode"`
		Data struct {
			Object json.RawMessage `json:"object"`
		} `json:"data"`
	}
	if json.Unmarshal(data, &event) != nil || event.ID == "" {
		return payment.Status{}, payment.ErrSignature
	}
	wantMode := "test"
	if c.production {
		wantMode = "live"
	}
	if event.Mode != wantMode {
		return payment.Status{}, errors.New("zeny: mode mismatch")
	}
	switch event.Type {
	case "webhook.test", "webhook.signature_check":
		return payment.Status{}, payment.ErrIgnored
	case "payment.paid":
	default:
		return payment.Status{}, payment.ErrIgnored
	}
	var pay struct {
		ID                   string `json:"id"`
		Object               string `json:"object"`
		Reference            string `json:"reference"`
		Description          string `json:"description"`
		PaymentLink          string `json:"paymentLink"`
		PaymentLinkReference string `json:"paymentLinkReference"`
		Status               string `json:"status"`
		Amount               money  `json:"amount"`
		AmountReceived       money  `json:"amountReceived"`
		LatestAttempt        *struct {
			Instrument string `json:"instrument"`
		} `json:"latestAttempt"`
	}
	if json.Unmarshal(event.Data.Object, &pay) != nil || pay.Object != "payment" || pay.Status != "paid" || !linkID.MatchString(pay.PaymentLink) {
		return payment.Status{}, errors.New("zeny: invalid payment event")
	}
	amount, err := parseIDR(pay.AmountReceived)
	if err != nil {
		amount, err = parseIDR(pay.Amount)
		if err != nil {
			return payment.Status{}, err
		}
	}
	order := pay.PaymentLinkReference
	if !orderID.MatchString(order) {
		order = pay.Description
	}
	if !orderID.MatchString(order) {
		link, err := c.getLink(ctx, pay.PaymentLink)
		if err != nil {
			return payment.Status{}, err
		}
		order = link.Reference
		if !orderID.MatchString(order) {
			order = link.Description
		}
	}
	if !orderID.MatchString(order) {
		return payment.Status{}, errors.New("zeny: missing order binding")
	}
	method := ""
	if pay.LatestAttempt != nil {
		method = pay.LatestAttempt.Instrument
	}
	return payment.Status{ID: order, Amount: amount, State: "paid", Paid: true, Method: method, Currency: "IDR", ProviderID: pay.PaymentLink}, nil
}

func (c *Client) verify(body []byte, timestamp, signature string) bool {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || ts <= 0 {
		return false
	}
	if d := time.Now().Unix() - ts; d > 300 || d < -300 {
		return false
	}
	mac := hmac.New(sha256.New, []byte(c.secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return subtle.ConstantTimeCompare([]byte(want), []byte(signature)) == 1
}

func (c *Client) getLink(ctx context.Context, id string) (paymentLink, error) {
	var link paymentLink
	if err := c.request(ctx, http.MethodGet, "/api/merchant/v1/payment-links/"+url.PathEscape(id), "", nil, &link); err != nil {
		return paymentLink{}, err
	}
	if link.Object != "payment_link" || link.ID != id {
		return paymentLink{}, errors.New("zeny: invalid payment link")
	}
	return link, nil
}

// Check looks up a payment link by its pl_… id (stored as the order's ProviderID).
func (c *Client) Check(ctx context.Context, id string) (payment.Status, error) {
	if !linkID.MatchString(id) {
		return payment.Status{}, payment.ErrNoTransaction
	}
	link, err := c.getLink(ctx, id)
	if err != nil {
		return payment.Status{}, err
	}
	order := link.Reference
	if !orderID.MatchString(order) {
		order = link.Description
	}
	if !orderID.MatchString(order) {
		return payment.Status{}, errors.New("zeny: missing order binding")
	}
	amount, err := parseIDR(link.Amount)
	if err != nil {
		return payment.Status{}, err
	}
	if link.PaidCount < 1 {
		return payment.Status{ID: order, Amount: amount, State: "pending", Currency: "IDR", ProviderID: link.ID}, nil
	}
	return payment.Status{ID: order, Amount: amount, State: "paid", Paid: true, Currency: "IDR", ProviderID: link.ID}, nil
}

// Cancel closes a payment link so it takes no new payments. A link that already
// took a payment cannot be canceled; close still stops further attempts.
func (c *Client) Cancel(ctx context.Context, id string) error {
	if !linkID.MatchString(id) {
		return errors.New("zeny: invalid payment link")
	}
	if err := c.request(ctx, http.MethodPost, "/api/merchant/v1/payment-links/"+url.PathEscape(id)+"/cancel", "", nil, nil); err == nil {
		return nil
	}
	return c.request(ctx, http.MethodPost, "/api/merchant/v1/payment-links/"+url.PathEscape(id)+"/close", "", nil, nil)
}
