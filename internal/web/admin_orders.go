package web

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func registerAdminOrders(mux *http.ServeMux, config Options) {
	mux.HandleFunc("GET /admin/orders", func(w http.ResponseWriter, r *http.Request) {
		p, _, ok := requireAdmin(w, r, config)
		if !ok {
			return
		}
		q := r.URL.Query()
		from, to, status, project := q.Get("from"), q.Get("to"), q.Get("status"), q.Get("project")
		for _, day := range []string{from, to} {
			if _, err := time.Parse(time.DateOnly, day); day != "" && err != nil {
				fail(w, p, "Tanggal tidak valid.", "Invalid date.", http.StatusBadRequest)
				return
			}
		}
		if to != "" && from > to {
			fail(w, p, "Rentang tanggal tidak valid.", "Invalid date range.", http.StatusBadRequest)
			return
		}

		store, ok := config.Shop.Store.(interface {
			Orders(context.Context) ([]shop.Order, error)
		})
		if !ok {
			fail(w, p, "Riwayat tidak tersedia.", "History unavailable.", http.StatusServiceUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		orders, err := store.Orders(ctx)
		if err != nil {
			fail(w, p, "Riwayat tidak dapat dimuat.", "Could not load history.", http.StatusServiceUnavailable)
			return
		}

		type transaction struct {
			shop.Order
			Date, Label, Pill string
		}
		projects := make(map[string]string)
		wib := time.FixedZone("WIB", 7*60*60)
		sort.Slice(orders, func(i, j int) bool {
			if orders[i].Created.Equal(orders[j].Created) {
				return orders[i].ID < orders[j].ID
			}
			return orders[i].Created.After(orders[j].Created)
		})
		var rows []transaction
		for _, order := range orders {
			id := strconv.Itoa(int(order.Product.Project))
			name := p.T(order.Product.ProjectName.ID, order.Product.ProjectName.EN)
			if name == "" {
				name = order.Product.ProjectSlug
			}
			if name == "" {
				name = p.T("Proyek ", "Project ") + id
			}
			if _, exists := projects[id]; !exists {
				projects[id] = name
			}
			created := order.Created.In(wib)
			day := created.Format(time.DateOnly)
			if day < from || (to != "" && day > to) || (project != "" && project != id) ||
				(status != "" && status != transactionStatus(order)) {
				continue
			}
			pill, label, _ := deskState(p, order)
			rows = append(rows, transaction{order, created.Format("2006-01-02 15:04"), label, pill})
		}

		const pageSize = 25
		last := max(1, (len(rows)+pageSize-1)/pageSize)
		number, _ := strconv.Atoi(q.Get("page"))
		number = min(last, max(1, number))
		q.Del("lang")
		pageLink := func(n int) string {
			q.Set("page", strconv.Itoa(n))
			return p.Href("/admin/orders?" + q.Encode())
		}
		var prev, next string
		if number > 1 {
			prev = pageLink(number - 1)
		}
		if number < last {
			next = pageLink(number + 1)
		}
		render(w, p, "admin_orders.html", struct {
			page
			From, To, Status, Project string
			Projects                  map[string]string
			Rows                      []transaction
			Prev, Next                string
		}{p, from, to, status, project, projects, rows[(number-1)*pageSize : min(number*pageSize, len(rows))], prev, next})
	})
}

func transactionStatus(order shop.Order) string {
	if order.Paid {
		return "paid"
	}
	if order.AwaitingPayment() {
		return "pending"
	}
	return "closed"
}
