FROM golang:1.27.5-alpine AS builder
WORKDIR /src/Ledger

COPY go.mod go.sum ./
RUN go mod download

COPY ledger.go ./
COPY internal/ ./internal/
# Ledger подключается к Gateway как библиотека.
RUN CGO_ENABLED=0 go build -buildmode=archive -o /out/ledger.a .

FROM alpine:latest AS runner
WORKDIR /app
COPY --from=builder /out/ledger.a ./ledger.a
COPY migrations/ ./migrations/
