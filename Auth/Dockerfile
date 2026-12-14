FROM golang:1.27.5-alpine AS builder
WORKDIR /src/Auth
COPY go.mod go.sum ./
RUN go mod download
COPY auth/ ./auth/
COPY cmd/ ./cmd/
COPY internal/ ./internal/
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/auth ./cmd/auth

FROM alpine:latest AS runner
WORKDIR /app
COPY --from=builder /out/auth ./auth
EXPOSE 50052
CMD ["./auth"]
