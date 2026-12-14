FROM golang:1.27.5-alpine AS builder
WORKDIR /src/Gateway

COPY go.mod go.sum ./
RUN go mod download

COPY ledger/ ./ledger/
COPY auth/ ./auth/
COPY main.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/gateway .

FROM alpine:latest AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
EXPOSE 8080
CMD ["./gateway"]
