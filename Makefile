# Как в Compose, переменные окружения имеют приоритет над .env.
MAKEFLAGS += -e
-include .env

ifeq ($(OS),Windows_NT)
EXE := .exe
endif

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go -C Gateway build -o ../bin/gateway$(EXE) .
	go -C Ledger build -o ../bin/ledger$(EXE) ./cmd/ledger

export DATABASE_URL REDIS_DB
test: export REDIS_ADDR ?= localhost:$(or $(REDIS_PORT),6379)
test:
	go -C Ledger test ./...
	go -C Gateway test ./...

migrate-up migrate-down: override export GOOSE_DRIVER := postgres
migrate-up migrate-down: override export GOOSE_DBSTRING = $(or $(DATABASE_URL),$(error Set DATABASE_URL or copy .env.example to .env))

migrate-up:
ifeq ($(USE_COMPOSE_DB),1)
	docker compose up -d --wait db
endif
	goose -dir ./Ledger/migrations up

migrate-down:
	goose -dir ./Ledger/migrations down

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose down

logs:
	docker compose logs -f gateway db

proto:
	protoc -I ./proto --go_out=./Ledger --go_opt=paths=source_relative --go-grpc_out=./Ledger --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
	protoc -I ./proto --go_out=./Gateway --go_opt=paths=source_relative --go-grpc_out=./Gateway --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
