package web

import (
	"sort"
	"strconv"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

// deskRow is one queue line on the admin desk: the order plus the words the
// page shows, so the template does not recompute status.
type deskRow struct {
	shop.Order
	Age, Pill, Label string
}

func presentQueue(p page, orders []shop.Order, now time.Time) []deskRow {
	sort.SliceStable(orders, func(i, j int) bool {
		return orders[i].Created.After(orders[j].Created)
	})
	rows := make([]deskRow, len(orders))
	for i, o := range orders {
		pill, label, _ := deskState(p, o)
		rows[i] = deskRow{Order: o, Age: deskAge(p, o.Created, now), Pill: pill, Label: label}
	}
	return rows
}

// deskState names where an order sits and what the owner should expect next.
// pill is a CSS hook: stuck, wait, done, or ended.
func deskState(p page, o shop.Order) (pill, label, next string) {
	switch {
	case o.Paid && o.Product.Account && !o.AccountDone:
		next = p.T("Lunas, tetapi Plus belum tertulis ke akun. Pengiriman dicoba lagi otomatis.", "Paid, but Plus is not on the account yet. Delivery keeps retrying.")
		if !o.EmailSent {
			next = p.T("Lunas. Plus belum aktif dan email belum terkirim.", "Paid. Plus is not on, and the email has not gone out.")
		}
		return "stuck", p.T("Plus tertunda", "Plus waiting"), next
	case o.Paid && !o.EmailSent:
		return "stuck",
			p.T("Email tertunda", "Email waiting"),
			p.T("Lunas. Email belum terkirim; percobaan otomatis berhenti setelah 23 jam.", "Paid. The email has not gone out; automatic tries stop after 23 hours.")
	case o.Paid:
		return "done",
			p.T("Selesai", "Done"),
			p.T("Lunas, dan email sudah terkirim.", "Paid, and the email was sent.")
	case o.AwaitingPayment():
		return "wait",
			p.T("Menunggu bayar", "Awaiting payment"),
			p.T("Belum dibayar. Status dicek setelah 10 menit, lalu pesanan ditinggalkan setelah 48 jam.", "Not paid yet. Status is checked after 10 minutes, then the order is abandoned after 48 hours.")
	case o.State == "expire":
		return "ended", p.T("Kedaluwarsa", "Expired"),
			p.T("Pembayaran kedaluwarsa sebelum lunas.", "Payment expired before it was paid.")
	case o.State == "cancel":
		return "ended", p.T("Dibatalkan", "Cancelled"),
			p.T("Pembayaran dibatalkan.", "Payment was cancelled.")
	case o.State == "deny" || o.State == "failure":
		return "ended", p.T("Gagal", "Failed"),
			p.T("Pembayaran gagal.", "Payment failed.")
	default:
		label = o.State
		if label == "" {
			label = p.T("Tidak diketahui", "Unknown")
		}
		return "ended", label, p.T("Pembayaran tidak selesai.", "Payment did not finish.")
	}
}

// deskAge is a short age for the queue. Dates older than two weeks stay as a day.
func deskAge(p page, created, now time.Time) string {
	if created.IsZero() {
		return ""
	}
	d := now.Sub(created)
	switch {
	case d < time.Minute:
		return p.T("baru saja", "just now")
	case d < time.Hour:
		n := strconv.Itoa(int(d.Minutes()))
		return p.T(n+" mnt", n+" min")
	case d < 24*time.Hour:
		n := strconv.Itoa(int(d.Hours()))
		return p.T(n+" jam", n+" h")
	case d < 14*24*time.Hour:
		n := strconv.Itoa(int(d.Hours() / 24))
		return p.T(n+" hari", n+" d")
	default:
		return created.UTC().Format("2006-01-02")
	}
}
