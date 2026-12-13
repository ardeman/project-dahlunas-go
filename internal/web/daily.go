package web

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func sendDaily(ctx context.Context, config Options, now time.Time) error {
	store, ok := config.Shop.Store.(interface {
		DailyReport(context.Context, string, func([]shop.Order) string) (string, error)
	})
	mail, canSend := config.Shop.Mailer.(interface {
		SendText(context.Context, string, string, string, string) error
	})
	if !ok || !canSend {
		return errors.New("daily report unavailable")
	}
	wib := time.FixedZone("WIB", 7*3600)
	day := now.In(wib).AddDate(0, 0, -1).Format(time.DateOnly)
	body, err := store.DailyReport(ctx, day, func(orders []shop.Order) string {
		return dailyText(orders, day, wib, config.Shop.BaseURL)
	})
	if err != nil || body == "" {
		return err
	}
	var failures error
	for email := range config.Admin.Emails {
		key := fmt.Sprintf("daily/%s/%x", day, sha256.Sum256([]byte(email)))
		err := mail.SendText(ctx, email, "Rekap transaksi / Daily sales · "+day+" WIB", body, key)
		failures = errors.Join(failures, err)
	}
	return failures
}

type sales struct {
	count  int
	amount int64
}
type breakdown map[string]sales

func (b breakdown) add(label string, price int64) {
	s := b[label]
	s.count++
	s.amount += price
	b[label] = s
}

func dailyText(orders []shop.Order, day string, wib *time.Location, base string) string {
	type summary struct{ total, products, methods breakdown }
	groups := map[string]summary{}
	var pending []string
	for _, o := range orders {
		paid := o.PaidAt
		if paid.IsZero() {
			paid = o.EmailFirstAttempt
		}
		if !o.Paid || paid.In(wib).Format(time.DateOnly) != day {
			continue
		}
		p := o.Product
		currency := p.CurrencyCode()
		g, ok := groups[currency]
		if !ok {
			g = summary{breakdown{}, breakdown{}, breakdown{}}
			groups[currency] = g
		}
		method := o.Method
		if method == "" {
			method = "Tidak diketahui / Unknown"
		}
		g.total.add("Total", p.Price)
		g.products.add(p.NameID+" ("+p.Slug+")", p.Price)
		g.methods.add(p.GatewayName()+" / "+method, p.Price)
		if o.DeliveryPending() {
			pending = append(pending, o.ID)
		}
	}
	if len(groups) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Pembayaran dikonfirmasi / Payments confirmed · %s WIB\n", day)
	for _, currency := range slices.Sorted(maps.Keys(groups)) {
		g := groups[currency]
		write := func(rows breakdown) {
			for _, name := range slices.Sorted(maps.Keys(rows)) {
				s := rows[name]
				price := shop.Product{Currency: currency, Price: s.amount}
				fmt.Fprintf(&b, "%s · %d transaksi / transactions · %s\n", name, s.count, price.FormattedPrice())
			}
		}
		b.WriteString("\n")
		write(g.total)
		b.WriteString("\nProduk / Products\n")
		write(g.products)
		b.WriteString("\nMetode pembayaran / Payment methods\n")
		write(g.methods)
	}
	slices.Sort(pending)
	fmt.Fprintf(&b, "\nPengiriman tertunda / Pending deliveries (%d)\n", len(pending))
	for _, id := range pending {
		fmt.Fprintln(&b, id)
	}
	fmt.Fprintf(&b, "\nDashboard admin / Admin dashboard\n%s/admin\n", base)
	return b.String()
}
