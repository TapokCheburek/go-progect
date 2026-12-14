package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	pb "Auth/auth/v1"
	"Auth/internal/grpcserver"
	"Auth/internal/repository/pg"
	"Auth/internal/service"

	_ "github.com/jackc/pgx/v5/stdlib"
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
		return errors.New("Auth: не удалось прочитать .env")
	}
	port := os.Getenv("AUTH_GRPC_PORT")
	if port == "" {
		port = "50052"
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return errors.New("Auth: некорректный AUTH_GRPC_PORT")
	}
	tokens := service.TokenConfig{
		Secret:   []byte(os.Getenv("JWT_SECRET")),
		Issuer:   os.Getenv("JWT_ISSUER"),
		Audience: os.Getenv("JWT_AUDIENCE"),
	}
	if len(tokens.Secret) < 32 || tokens.Issuer == "" || tokens.Audience == "" {
		return errors.New("Auth: укажите JWT_SECRET (минимум 32 байта), JWT_ISSUER и JWT_AUDIENCE")
	}
	ttl, err := time.ParseDuration(os.Getenv("JWT_TTL"))
	if err != nil || ttl < time.Second {
		return errors.New("Auth: укажите JWT_TTL от 1s, например 15m")
	}
	tokens.TTL = ttl

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("Auth: укажите DATABASE_URL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return errors.New("Auth: проверьте DATABASE_URL")
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	if err := db.PingContext(ctx); err != nil {
		return errors.New("Auth: не удалось подключиться к PostgreSQL")
	}

	auth, err := service.New(pg.New(db), tokens)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp4", "0.0.0.0:"+port)
	if err != nil {
		return fmt.Errorf("Auth: не удалось открыть порт %s: %w", port, err)
	}
	server := grpc.NewServer()
	pb.RegisterAuthServiceServer(server, grpcserver.New(auth))
	go func() {
		<-ctx.Done()
		server.GracefulStop()
	}()
	log.Printf("Auth: gRPC-сервер слушает %s", listener.Addr())
	return server.Serve(listener)
}
