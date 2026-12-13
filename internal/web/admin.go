package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/admin"
	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

const adminCookie = csrfCookie // Firebase Hosting forwards only __session.

func registerAdmin(mux *http.ServeMux, config Options) {
	if config.Admin == nil || config.Shop == nil {
		return
	}
	auth := config.Admin

	mux.HandleFunc("GET /admin/login", func(w http.ResponseWriter, r *http.Request) {
		p := newPage(r, config)
		if email, err := adminEmail(r, auth); err == nil {
			http.Redirect(w, r, p.Href("/admin"), http.StatusSeeOther)
			_ = email
			return
		}
		w.Header().Set("X-Robots-Tag", "noindex")
		render(w, p, "admin_login.html", struct {
			page
			ClientID string
		}{p, auth.ClientID})
	})

	mux.HandleFunc("POST /admin/session", func(w http.ResponseWriter, r *http.Request) {
		p := newPage(r, config)
		if err := r.ParseForm(); err != nil {
			fail(w, p, "Permintaan tidak valid.", "Invalid request.", http.StatusBadRequest)
			return
		}
		email, err := auth.VerifyIDToken(r.Context(), r.PostForm.Get("id_token"))
		if err != nil {
			fail(w, p, "Masuk ditolak.", "Sign-in rejected.", http.StatusUnauthorized)
			return
		}
		value, err := auth.Session(email)
		if err != nil {
			fail(w, p, "Masuk ditolak.", "Sign-in rejected.", http.StatusUnauthorized)
			return
		}
		secure := strings.HasPrefix(config.Shop.BaseURL, "https://")
		http.SetCookie(w, &http.Cookie{
			Name: adminCookie, Value: value, Path: "/", HttpOnly: true, Secure: secure,
			SameSite: http.SameSiteStrictMode, MaxAge: int((12 * time.Hour).Seconds()),
		})
		http.Redirect(w, r, p.Href("/admin"), http.StatusSeeOther)
	})

	mux.HandleFunc("POST /admin/logout", func(w http.ResponseWriter, r *http.Request) {
		p := newPage(r, config)
		secure := config.Shop != nil && strings.HasPrefix(config.Shop.BaseURL, "https://")
		http.SetCookie(w, &http.Cookie{
			Name: adminCookie, Value: "", Path: "/", HttpOnly: true, Secure: secure,
			SameSite: http.SameSiteStrictMode, MaxAge: -1,
		})
		http.Redirect(w, r, p.Href("/admin/login"), http.StatusSeeOther)
	})

	mux.HandleFunc("GET /admin", func(w http.ResponseWriter, r *http.Request) {
		p, email, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		now := time.Now()
		undelivered, _ := config.Shop.Store.Undelivered(r.Context())
		unpaid, _ := config.Shop.Store.Unpaid(r.Context())
		w.Header().Set("X-Robots-Tag", "noindex")
		render(w, p, "admin_home.html", struct {
			page
			Email               string
			Undelivered, Unpaid []deskRow
			Lookup              string
		}{p, email, presentQueue(p, undelivered, now), presentQueue(p, unpaid, now), r.URL.Query().Get("id")})
	})

	mux.HandleFunc("GET /admin/orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, email, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		o, err := config.Shop.Store.Get(r.Context(), r.PathValue("id"))
		if errors.Is(err, shop.ErrNotFound) || err != nil {
			fail(w, p, "Pesanan tidak ditemukan.", "Order not found.", http.StatusNotFound)
			return
		}
		pill, label, next := deskState(p, o)
		w.Header().Set("X-Robots-Tag", "noindex")
		render(w, p, "admin_order.html", struct {
			page
			Email                  string
			Order                  shop.Order
			Age, Pill, Label, Next string
		}{p, email, o, deskAge(p, o.Created, time.Now()), pill, label, next})
	})

	mux.HandleFunc("GET /admin/lookup", func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		id := strings.TrimSpace(r.URL.Query().Get("id"))
		if id == "" {
			http.Redirect(w, r, p.Href("/admin"), http.StatusSeeOther)
			return
		}
		http.Redirect(w, r, p.Href("/admin/orders/"+url.PathEscape(id)), http.StatusSeeOther)
	})

	registerAdminOrders(mux, config)
	mux.HandleFunc("GET /admin/activations", func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		render(w, p, "admin_activations.html", struct {
			page
			Reset, Notice string
		}{p, r.URL.Query().Get("code"), r.URL.Query().Get("notice")})
	})

	mux.HandleFunc("POST /admin/activations/reset", func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		if err := r.ParseForm(); err != nil {
			fail(w, p, "Permintaan tidak valid.", "Invalid request.", http.StatusBadRequest)
			return
		}
		codeID := strings.ToLower(strings.TrimSpace(r.PostForm.Get("code_id")))
		_, err := config.Shop.ResetActivation(r.Context(), codeID)
		notice := "reset"
		if errors.Is(err, shop.ErrNotFound) {
			notice = "missing"
		} else if errors.Is(err, shop.ErrInput) {
			notice = "invalid"
		} else if err != nil {
			fail(w, p, "Reset gagal.", "Reset failed.", http.StatusConflict)
			return
		}
		q := url.Values{"notice": {notice}, "code": {codeID}}
		if p.chosen {
			q.Set("lang", p.Lang)
		}
		http.Redirect(w, r, "/admin/activations?"+q.Encode(), http.StatusSeeOther)
	})
}

func requireAdmin(w http.ResponseWriter, r *http.Request, config Options) (page, string, bool) {
	p := newPage(r, config)
	email, err := adminEmail(r, config.Admin)
	if err != nil {
		http.Redirect(w, r, p.Href("/admin/login"), http.StatusSeeOther)
		return p, "", false
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex")
	return p, email, true
}

func adminEmail(r *http.Request, auth *admin.Auth) (string, error) {
	c, err := r.Cookie(adminCookie)
	if err != nil {
		return "", admin.ErrUnauthorized
	}
	return auth.EmailFromSession(c.Value)
}
