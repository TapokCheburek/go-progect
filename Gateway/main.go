package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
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
	conn, err := ledger.OpenDatabase()
	if err != nil {
		return fmt.Errorf("Ledger: %w", err)
	}
	defer conn.Close()

	const budgetsPath = "../Ledger/budgets.json"
	data, err := os.ReadFile(budgetsPath)
	if err != nil {
		return fmt.Errorf("read budgets: %w", err)
	}
	if err := ledger.LoadBudgets(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("load budgets from %s: %w", budgetsPath, err)
	}
	ledger.SetBudget(ledger.NewBudget("Переводы", 2000))

	root := http.NewServeMux()
	root.HandleFunc("/ping", getPing)
	root.Handle("/api/", http.StripPrefix("/api", API.NewAPIRouter()))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      middleware.Logging(root),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}
	log.Printf("Gateway listening on %s", server.Addr)
	return server.ListenAndServe()
}
