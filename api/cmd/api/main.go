package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/gantido8893-dotcom/TradeBlock/api/internal/auth"
	"github.com/gantido8893-dotcom/TradeBlock/api/internal/httpapi"
	"github.com/gantido8893-dotcom/TradeBlock/api/internal/store"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	databaseURL := os.Getenv("DATABASE_URL")
	jwksURL := os.Getenv("SUPABASE_JWKS_URL")
	if databaseURL == "" || jwksURL == "" {
		log.Fatal("DATABASE_URL and SUPABASE_JWKS_URL are required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	pool, err := store.Connect(ctx, databaseURL)
	cancel()
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	api := httpapi.New(store.New(pool), auth.NewVerifier(jwksURL))

	addr := ":" + port
	log.Printf("api listening on %s", addr)
	if err := http.ListenAndServe(addr, withCORS(api.Routes())); err != nil {
		log.Fatal(err)
	}
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
