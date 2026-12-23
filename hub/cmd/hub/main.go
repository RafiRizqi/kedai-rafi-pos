package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pos/hub/internal/api"
	"pos/hub/internal/db"
)

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOrDefault("HUB_ADDR", ":8080")
	dbPath := envOrDefault("HUB_DB_PATH", "./data/pos.sqlite")
	seedPath := envOrDefault("HUB_SEED_PATH", "./seed/m0_seed.json")

	pools, err := db.Open(dbPath)
	if err != nil {
		log.Fatalf("gagal membuka database: %v", err)
	}
	defer func() {
		if err := pools.Close(); err != nil {
			log.Printf("error saat menutup database: %v", err)
		}
	}()

	seeded, err := db.SeedIfEmpty(context.Background(), pools, seedPath)
	if err != nil {
		log.Fatalf("gagal menjalankan seed: %v", err)
	}
	if seeded {
		log.Printf("seed awal Kedai Rafi dimuat dari %s", seedPath)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(pools),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("Kedai Rafi POS Hub (M0) berjalan di http://localhost%s (db: %s)", addr, dbPath)
		errCh <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("menerima sinyal %v, menutup server...", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server berhenti dengan error: %v", err)
		}
	}
}
