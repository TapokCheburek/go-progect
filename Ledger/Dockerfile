FROM golang:1.27.5-alpine AS builder
WORKDIR /src/Ledger

COPY go.mod go.sum ./
RUN go mod download

COPY ledger.go ./
COPY internal/ ./internal/
COPY ledger/ ./ledger/
COPY cmd/ledger/ ./cmd/ledger/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/ledger ./cmd/ledger

FROM alpine:latest AS runner
WORKDIR /app
COPY --from=builder /out/ledger ./ledger
COPY migrations/ ./migrations/
EXPOSE 50051
CMD ["./ledger"]
