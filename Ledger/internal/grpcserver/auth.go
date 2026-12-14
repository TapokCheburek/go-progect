package grpcserver

import (
	"context"
	"strings"

	"Ledger/internal/identity"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Authenticate защищает и прямые вызовы Ledger в обход Gateway.
func Authenticate(secret []byte, issuer, audience string) grpc.UnaryServerInterceptor {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer), jwt.WithAudience(audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(),
	)
	key := func(*jwt.Token) (any, error) { return secret, nil }
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		auth := metadata.ValueFromIncomingContext(ctx, "authorization")
		if len(auth) != 1 || !strings.HasPrefix(auth[0], "Bearer ") {
			return nil, status.Error(codes.Unauthenticated, "unauthorized")
		}
		var claims jwt.RegisteredClaims
		token, err := parser.ParseWithClaims(strings.TrimPrefix(auth[0], "Bearer "), &claims, key)
		if err != nil || !token.Valid || claims.Subject == "" {
			return nil, status.Error(codes.Unauthenticated, "unauthorized")
		}
		return handler(identity.WithUserID(ctx, claims.Subject), req)
	}
}
