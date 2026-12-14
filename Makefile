# Как в Compose, переменные окружения имеют приоритет над .env.
MAKEFLAGS += -e
-include .env

ifeq ($(OS),Windows_NT)
EXE := .exe
endif

.PHONY: build test migrate-up migrate-down compose-up compose-down logs proto

build:
	go -C Auth build -o ../bin/auth$(EXE) ./cmd/auth
	go -C Gateway build -o ../bin/gateway$(EXE) .
	go -C Ledger build -o ../bin/ledger$(EXE) ./cmd/ledger

export DATABASE_URL REDIS_DB
test: export REDIS_ADDR ?= localhost:$(or $(REDIS_PORT),6379)
test:
	go -C Auth test ./...
	go -C Ledger test ./...
	go -C Gateway test ./...

migrate-up migrate-down: override export GOOSE_DRIVER := postgres
migrate-up migrate-down: override export GOOSE_DBSTRING = $(or $(DATABASE_URL),$(error Set DATABASE_URL or copy .env.example to .env))

migrate-up:
ifeq ($(USE_COMPOSE_DB),1)
	docker compose up -d --wait db
endif
	goose -dir ./Ledger/migrations up
	goose -table auth_goose_db_version -dir ./Auth/migrations up

migrate-down:
ifeq ($(SERVICE),Auth)
	goose -table auth_goose_db_version -dir ./Auth/migrations down
else
	goose -dir ./Ledger/migrations down
endif

compose-up:
	docker compose up -d --build --wait

compose-down:
	docker compose --profile tunnel down

logs:
	docker compose logs -f gateway auth ledger db

proto:
	protoc -I ./proto --go_out=./Auth --go_opt=paths=source_relative --go-grpc_out=./Auth --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
	protoc -I ./proto --go_out=./Gateway --go_opt=paths=source_relative --go-grpc_out=./Gateway --go-grpc_opt=paths=source_relative proto/auth/v1/auth.proto
	protoc -I ./proto --go_out=./Ledger --go_opt=paths=source_relative --go-grpc_out=./Ledger --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
	protoc -I ./proto --go_out=./Gateway --go_opt=paths=source_relative --go-grpc_out=./Gateway --go-grpc_opt=paths=source_relative proto/ledger/v1/ledger.proto
