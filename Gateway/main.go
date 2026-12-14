package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	authpb "Gateway/auth/v1"
	"Gateway/internal/API"
	"Gateway/internal/middleware"
	pb "Gateway/ledger/v1"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials/insecure"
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
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("Gateway: не удалось прочитать .env")
	}
	secret := []byte(os.Getenv("JWT_SECRET"))
	issuer, audience := os.Getenv("JWT_ISSUER"), os.Getenv("JWT_AUDIENCE")
	if len(secret) < 32 || issuer == "" || audience == "" {
		return errors.New("Gateway: укажите JWT_SECRET (минимум 32 байта), JWT_ISSUER и JWT_AUDIENCE")
	}
	requestTimeout, err := timeoutFromEnv("REQUEST_TIMEOUT", 2*time.Second)
	if err != nil {
		return err
	}
	readTimeout, err := timeoutFromEnv("HTTP_READ_TIMEOUT", 5*time.Second)
	if err != nil {
		return err
	}
	writeTimeout, err := timeoutFromEnv("HTTP_WRITE_TIMEOUT", 10*time.Second)
	if err != nil {
		return err
	}

	addr := os.Getenv("LEDGER_ADDR")
	if addr == "" {
		addr = "localhost:50051"
	}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableServiceConfig(), // В Docker не ждём настройки gRPC из DNS TXT.
	)
	if err != nil {
		return fmt.Errorf("Gateway: создание gRPC-клиента Ledger: %w", err)
	}
	defer conn.Close()
	conn.Connect()
	go logLedgerConnection(conn, addr)
	client := pb.NewLedgerServiceClient(conn)

	authAddr := os.Getenv("AUTH_ADDR")
	if authAddr == "" {
		authAddr = "localhost:50052"
	}
	authConn, err := grpc.NewClient(authAddr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDisableServiceConfig(),
	)
	if err != nil {
		return fmt.Errorf("Gateway: создание gRPC-клиента Auth: %w", err)
	}
	defer authConn.Close()

	root := http.NewServeMux()
	root.HandleFunc("/ping", getPing)
	API.RegisterAuthRoutes(root, authpb.NewAuthServiceClient(authConn))
	api := http.StripPrefix("/api", API.NewAPIRouter(client))
	root.Handle("/api/", middleware.JWT(api, secret, issuer, audience))

	server := &http.Server{
		Addr:         ":8080",
		Handler:      middleware.Logging(middleware.Timeout(root, requestTimeout)),
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
	}
	log.Printf("Gateway listening on %s", server.Addr)
	return server.ListenAndServe()
}

func timeoutFromEnv(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return 0, fmt.Errorf("Gateway: укажите положительную длительность для %s, например 2s", name)
	}
	return timeout, nil
}

func logLedgerConnection(conn *grpc.ClientConn, addr string) {
	for {
		state := conn.GetState()
		switch state {
		case connectivity.Ready:
			log.Printf("Gateway: подключился к Ledger по gRPC (LEDGER_ADDR=%s)", addr)
			return
		case connectivity.Shutdown:
			return
		}
		conn.WaitForStateChange(context.Background(), state)
	}
}
