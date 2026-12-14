package middleware

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"google.golang.org/grpc/metadata"
)

func JWT(next http.Handler, secret []byte, issuer, audience string) http.Handler {
	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(issuer), jwt.WithAudience(audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(),
	)
	key := func(*jwt.Token) (any, error) { return secret, nil }
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Values("Authorization")
		if len(auth) == 1 {
			parts := strings.Fields(auth[0])
			if len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
				var claims jwt.RegisteredClaims
				token, err := parser.ParseWithClaims(parts[1], &claims, key)
				if err == nil && token.Valid && claims.Subject != "" {
					// Ledger проверяет подпись и получает владельца из того же JWT.
					ctx := metadata.AppendToOutgoingContext(r.Context(), "authorization", "Bearer "+parts[1])
					next.ServeHTTP(w, r.WithContext(ctx))
					return
				}
			}
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(map[string]string{"error": "unauthorized"})
	})
}
