package web

import (
	"crypto/subtle"
	"encoding/json"
	"log"
	"net/http"
	"time"
)

// registerTasks serves the delivery and payment sweep for Cloud Scheduler. It is routed
// only when a task token is configured, and the token is checked first.
func registerTasks(mux *http.ServeMux, config Options) {
	if config.Shop == nil || config.TaskToken == "" {
		return
	}
	if config.Production && config.Admin != nil {
		mux.HandleFunc("POST /tasks/daily", func(w http.ResponseWriter, r *http.Request) {
			if !authorized(r, config.TaskToken) {
				http.Error(w, "Unauthorized", 401)
				return
			}
			if err := sendDaily(r.Context(), config, time.Now()); err != nil {
				log.Print("daily report failed")
				http.Error(w, "daily report failed", 503)
				return
			}
			w.WriteHeader(204)
		})
	}
	mux.HandleFunc("POST /tasks/deliveries", func(w http.ResponseWriter, r *http.Request) {
		if !authorized(r, config.TaskToken) {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		report, err := config.Shop.Sweep(r.Context())
		if err != nil {
			log.Printf("delivery sweep failed: %v", err)
			http.Error(w, "sweep failed", http.StatusServiceUnavailable)
			return
		}
		// Log-based alerts match this fixed text; order IDs carry no buyer data.
		for _, id := range report.Review {
			log.Printf("delivery needs review: order %s (automatic email retries stopped)", id)
		}
		for _, id := range report.PaymentReview {
			log.Printf("payment needs review: order %s (gateway status did not match the order)", id)
		}
		for _, id := range report.Confirmed {
			log.Printf("payment confirmed by sweep: order %s (notification missing)", id)
		}
		if report.Pending > 0 {
			log.Printf("delivery sweep: %d orders still pending", report.Pending)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]int{"delivered": report.Delivered, "pending": report.Pending, "review": len(report.Review), "confirmed": len(report.Confirmed), "paymentReview": len(report.PaymentReview)})
	})
}

func authorized(r *http.Request, token string) bool {
	return subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) == 1
}
