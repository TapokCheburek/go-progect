# docker build --build-context ledger-src=./Ledger -t hw2-gateway ./Gateway
FROM golang:1.27.5-alpine AS builder
WORKDIR /src/Gateway

COPY go.mod go.sum ./
COPY --from=ledger-src /go.mod /go.sum /src/Ledger/
RUN go mod download

COPY --from=ledger-src /ledger.go /src/Ledger/
COPY --from=ledger-src /internal/ /src/Ledger/internal/
COPY main.go ./
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/gateway .

FROM alpine:latest AS runner
WORKDIR /app
COPY --from=builder /out/gateway ./gateway
EXPOSE 8080
CMD ["./gateway"]
