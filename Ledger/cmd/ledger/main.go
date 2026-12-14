package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	ledger "Ledger"
	"Ledger/internal/grpcserver"
	pb "Ledger/ledger/v1"

	"github.com/joho/godotenv"
	"google.golang.org/grpc"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("Ledger: не удалось прочитать .env")
	}
	secret := []byte(os.Getenv("JWT_SECRET"))
	issuer, audience := os.Getenv("JWT_ISSUER"), os.Getenv("JWT_AUDIENCE")
	if len(secret) < 32 || issuer == "" || audience == "" {
		return errors.New("Ledger: укажите JWT_SECRET (минимум 32 байта), JWT_ISSUER и JWT_AUDIENCE")
	}
	port := os.Getenv("GRPC_PORT")
	if port == "" {
		port = "50051"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return errors.New("Ledger: GRPC_PORT должен быть числом от 1 до 65535")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	svc, closeFn, err := ledger.NewService(ctx)
	if err != nil {
		return fmt.Errorf("Ledger: %w", err)
	}
	defer closeFn()

	listener, err := net.Listen("tcp4", "0.0.0.0:"+port)
	if err != nil {
		return fmt.Errorf("Ledger: не удалось открыть порт %s: %w", port, err)
	}

	server := grpc.NewServer(grpc.UnaryInterceptor(grpcserver.Authenticate(secret, issuer, audience)))
	pb.RegisterLedgerServiceServer(server, grpcserver.New(svc))
	go func() {
		<-ctx.Done()
		server.GracefulStop()
	}()

	log.Printf("Ledger: gRPC-сервер слушает %s", listener.Addr())
	return server.Serve(listener)
}
