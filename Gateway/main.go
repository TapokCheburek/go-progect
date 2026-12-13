package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"Gateway/internal/API"
	"Gateway/internal/middleware"
	ledger "Ledger"
)

func getPing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode("pong")
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	svc, closeFn, err := ledger.NewService(context.Background())
	if err != nil {
		return fmt.Errorf("Ledger: %w", err)
	}
	defer closeFn()

	root := http.NewServeMux()
	root.HandleFunc("/ping", getPing)
	root.Handle("/api/", http.StripPrefix("/api", API.NewAPIRouter(svc)))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      middleware.Logging(middleware.Timeout(root)),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("Gateway listening on %s", server.Addr)
	return server.ListenAndServe()
}
