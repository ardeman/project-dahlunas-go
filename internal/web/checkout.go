package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/account"
	"github.com/ardeman/project-dahlunas-go/internal/payment"
	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func accountVerify(secret, token string) (account.Claims, error) {
	return account.VerifyToken(secret, token, time.Now().UTC())
}

func render(w http.ResponseWriter, p page, name string, data any) {
	p.header(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, name, data); err != nil {
		http.Error(w, p.T("Halaman gagal dimuat", "Page failed"), 500)
	}
}

// fail answers with an error page in the visitor's language, keeping the
// site's navigation.
func fail(w http.ResponseWriter, p page, id, en string, code int) {
	p.header(w)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	pages.ExecuteTemplate(w, "error.html", struct {
		page
		Message string
	}{p, p.T(id, en)})
}

func registerShop(mux *http.ServeMux, config Options) {
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		fail(w, newPage(r, config), "Halaman tidak ditemukan.", "Page not found.", http.StatusNotFound)
	})
	for _, path := range []string{"/terms", "/privacy", "/refunds"} {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			p := newPage(r, config)
			render(w, p, "policy.html", p)
		})
	}
	if config.Shop == nil {
		return
	}
	s := config.Shop
	limiter := &checkoutLimiter{}
	mux.HandleFunc("POST /checkout", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		p := newPage(r, config)
		if !limiter.allow(time.Now()) {
			w.Header().Set("Retry-After", "2")
			fail(w, p, "Terlalu banyak permintaan. Coba lagi nanti.", "Too many requests. Try again shortly.", http.StatusTooManyRequests)
			return
		}
		base, _ := url.Parse(s.BaseURL)
		if origin := r.Header.Get("Origin"); origin != "" && origin != base.Scheme+"://"+base.Host {
			http.Error(w, "Forbidden", 403)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		if r.ParseForm() != nil {
			fail(w, p, "Formulir tidak valid.", "Invalid form.", 400)
			return
		}
		cookie, err := r.Cookie(csrfCookie)
		if err != nil || len(cookie.Value) != 64 || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(r.PostForm.Get("csrf"))) != 1 {
			fail(w, p, "Muat ulang halaman.", "Reload the page.", 403)
			return
		}
		if r.PostForm.Get("accept") != "yes" {
			fail(w, p, "Setujui ketentuan.", "Accept the terms.", 400)
			return
		}
		product, email, accountToken := r.PostForm.Get("product"), strings.TrimSpace(r.PostForm.Get("email")), strings.TrimSpace(r.PostForm.Get("account_token"))
		gateway := r.PostForm.Get("gateway")
		if gateway == "" {
			gateway = s.DefaultGateway(cookie.Value)
		}
		// Each rendered form has its own CSRF value, so it also identifies a
		// resubmission. Check before the bot verifier, whose tokens work once.
		if o, err := s.Submitted(r.Context(), cookie.Value, product, email, accountToken, gateway); err == nil {
			http.Redirect(w, r, p.Href(o.Path()), http.StatusSeeOther)
			return
		} else if !errors.Is(err, shop.ErrNotFound) {
			fail(w, p, "Pembayaran belum tersedia. Coba lagi nanti.", "Checkout unavailable. Try again later.", 503)
			return
		}
		if config.BotVerifier != nil {
			ok, err := config.BotVerifier.Verify(r.Context(), r.PostForm.Get("cf-turnstile-response"))
			if err != nil {
				fail(w, p, "Verifikasi belum tersedia. Coba lagi nanti.", "Verification unavailable. Try again later.", http.StatusServiceUnavailable)
				return
			}
			if !ok {
				fail(w, p, "Muat ulang halaman dan ulangi verifikasi.", "Reload the page and complete verification again.", http.StatusForbidden)
				return
			}
		}
		o, err := s.CreateOnce(r.Context(), cookie.Value, product, email, accountToken, p.Lang, gateway)
		if errors.Is(err, shop.ErrInput) {
			fail(w, p, "Produk atau email tidak valid. Buka Plus dari Catat Saja jika itu yang dibeli.", "Invalid product or email. Open Plus from Catat Saja for that purchase.", 400)
			return
		}
		if err != nil {
			fail(w, p, "Pembayaran belum tersedia. Coba lagi nanti.", "Checkout unavailable. Try again later.", 503)
			return
		}
		http.Redirect(w, r, p.Href(o.Path()), http.StatusSeeOther)
	})
	// The order link's token authorizes this, like viewing the code does. The
	// order page sends no referrer, so its forms carry no usable Origin.
	mux.HandleFunc("POST /orders/{id}/{token}/change", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		p := newPage(r, config)
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		_ = r.ParseForm()
		if !limiter.allow(time.Now()) {
			w.Header().Set("Retry-After", "2")
			fail(w, p, "Terlalu banyak permintaan. Coba lagi nanti.", "Too many requests. Try again shortly.", http.StatusTooManyRequests)
			return
		}
		o, err := s.ChangePayment(r.Context(), r.PathValue("id"), r.PathValue("token"), r.PostFormValue("gateway"), p.Lang)
		if errors.Is(err, shop.ErrNotFound) {
			fail(w, p, "Halaman tidak ditemukan.", "Page not found.", http.StatusNotFound)
			return
		}
		if errors.Is(err, shop.ErrInput) {
			fail(w, p, "Metode pembayaran pesanan ini tidak bisa diganti. Pembayaran yang lama masih berlaku.", "This order's payment method can't be changed. The existing payment still stands.", http.StatusConflict)
			return
		}
		if err != nil {
			fail(w, p, "Metode pembayaran belum bisa diganti. Kembali ke halaman pesanan dan coba lagi sebentar lagi.", "The payment method can't be changed right now. Go back to the order page and try again shortly.", 503)
			return
		}
		http.Redirect(w, r, p.Href(o.Path()), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /orders/{id}/{token}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		p := newPage(r, config)
		o, err := s.View(r.Context(), r.PathValue("id"), r.PathValue("token"))
		if errors.Is(err, shop.ErrNotFound) {
			fail(w, p, "Halaman tidak ditemukan.", "Page not found.", http.StatusNotFound)
			return
		}
		if err != nil {
			fail(w, p, "Coba lagi nanti.", "Try again later.", 503)
			return
		}
		var other []string
		for _, name := range s.AvailableGateways() {
			if name != o.Product.GatewayName() {
				other = append(other, name)
			}
		}
		render(w, p, "order.html", struct {
			page
			Order         shop.Order
			Website, Poll string
			Slow          bool
			OtherGateways []string
		}{p, o, website(config, o), deliveryPoll(o, time.Now()), deliverySlow(o, time.Now()), other})
	})
	for _, gateway := range []string{payment.Midtrans, payment.Zeny} {
		if !s.HasGateway(gateway) {
			continue
		}
		name := gateway
		mux.HandleFunc("POST /webhooks/"+name, func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			data, err := io.ReadAll(r.Body)
			if err != nil {
				http.Error(w, "Invalid notification", 400)
				return
			}
			signature := r.Header.Get("X-Signature")
			if name == payment.Zeny {
				signature = r.Header.Get("Webhook-Timestamp") + "\t" + r.Header.Get("Webhook-Signature")
			}
			err = s.NotifyGateway(r.Context(), name, data, signature)
			if errors.Is(err, payment.ErrIgnored) {
				w.WriteHeader(200)
				return
			}
			if errors.Is(err, payment.ErrSignature) {
				http.Error(w, "Invalid signature", 401)
				return
			}
			if err != nil {
				http.Error(w, "Retry notification", 503)
				return
			}
			w.Write([]byte("ok"))
		})
	}
}

// csrfCookie is __session because Firebase Hosting strips every other cookie
// before a request reaches Cloud Run.
const csrfCookie = "__session"

func checkoutForm(w http.ResponseWriter, r *http.Request, config Options, g shop.Group) {
	var token string
	// A closed shop shows the form disabled, so it needs no CSRF cookie.
	if config.Shop != nil {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			http.Error(w, "Unavailable", 503)
			return
		}
		token = hex.EncodeToString(b)
		http.SetCookie(w, &http.Cookie{Name: csrfCookie, Value: token, Path: "/", HttpOnly: true, Secure: strings.HasPrefix(config.Shop.BaseURL, "https://"), SameSite: http.SameSiteStrictMode, MaxAge: 3600})
		w.Header().Set("Cache-Control", "no-store")
	}
	accountToken := strings.TrimSpace(r.URL.Query().Get("token"))
	accountEmail := ""
	if g.Account && accountToken != "" && config.Shop != nil && config.Shop.CheckoutSecret != "" {
		if claims, err := accountVerify(config.Shop.CheckoutSecret, accountToken); err == nil {
			accountEmail = claims.Email
		} else {
			accountToken = ""
		}
	}
	p := newPage(r, config)
	if accountEmail != "" {
		p.accountToken = accountToken
	}
	var gateways []string
	var defaultGateway string
	if config.Shop != nil {
		gateways = config.Shop.AvailableGateways()
		if len(gateways) > 0 {
			defaultGateway = config.Shop.DefaultGateway(token)
		}
	}
	render(w, p, "project.html", struct {
		page
		CSRF           string
		Group          shop.Group
		Listing        bool
		AccountToken   string
		AccountEmail   string
		Gateways       []string
		DefaultGateway string
	}{p, token, g, len(config.groups()) > 1, accountToken, accountEmail, gateways, defaultGateway})
}

// website is the project's home page; stored orders don't carry it.
func website(config Options, o shop.Order) string {
	slug := o.GroupSlug()
	for _, g := range config.groups() {
		if g.Slug == slug {
			return g.Website
		}
	}
	return ""
}

// deliveryPoll is how often the page of a paid order checks its delivery, empty
// when there is nothing left to wait for. Delivery starts as payment settles.
func deliveryPoll(o shop.Order, now time.Time) string {
	if !o.DeliveryPending() {
		return ""
	}
	if !deliverySlow(o, now) {
		return "5s"
	}
	if now.Sub(o.EmailFirstAttempt) < time.Hour {
		return "30s"
	}
	return ""
}

// deliverySlow reports a delivery still unfinished long after it should be.
func deliverySlow(o shop.Order, now time.Time) bool {
	return o.DeliveryPending() && !o.EmailFirstAttempt.IsZero() && now.Sub(o.EmailFirstAttempt) >= 2*time.Minute
}
