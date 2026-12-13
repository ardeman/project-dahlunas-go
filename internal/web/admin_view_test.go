package web

import (
	"testing"
	"time"

	"github.com/ardeman/project-dahlunas-go/internal/shop"
)

func TestDeskStateAndAge(t *testing.T) {
	id := page{Lang: "id"}
	en := page{Lang: "en"}
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

	paid := shop.Order{Paid: true, EmailSent: true, State: "settlement"}
	if pill, label, _ := deskState(id, paid); pill != "done" || label != "Selesai" {
		t.Fatal(pill, label)
	}
	waiting := shop.Order{State: "pending"}
	if pill, label, next := deskState(en, waiting); pill != "wait" || label != "Awaiting payment" || next == "" {
		t.Fatal(pill, label, next)
	}
	stuck := shop.Order{Paid: true, Product: shop.Product{Account: true}}
	if pill, _, next := deskState(id, stuck); pill != "stuck" || next == "" {
		t.Fatal(pill, next)
	}
	if pill, label, _ := deskState(id, shop.Order{State: "expire"}); pill != "ended" || label != "Kedaluwarsa" {
		t.Fatal(pill, label)
	}

	if got := deskAge(id, now.Add(-30*time.Second), now); got != "baru saja" {
		t.Fatal(got)
	}
	if got := deskAge(en, now.Add(-5*time.Minute), now); got != "5 min" {
		t.Fatal(got)
	}
	if got := deskAge(id, now.Add(-3*time.Hour), now); got != "3 jam" {
		t.Fatal(got)
	}
	if got := deskAge(id, now.Add(-48*time.Hour), now); got != "2 hari" {
		t.Fatal(got)
	}
	if got := deskAge(en, time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC), now); got != "2026-01-02" {
		t.Fatal(got)
	}

	rows := presentQueue(id, []shop.Order{
		{ID: "old", Created: now.Add(-2 * time.Hour)},
		{ID: "new", Created: now.Add(-time.Minute)},
	}, now)
	if len(rows) != 2 || rows[0].ID != "new" || rows[1].ID != "old" {
		t.Fatal(rows)
	}
}
