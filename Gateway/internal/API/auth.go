package API

import (
	"encoding/json"
	"io"
	"net/http"

	pb "Gateway/auth/v1"
	"Gateway/internal/middleware"
)

type authHandler struct {
	client pb.AuthServiceClient
}

func RegisterAuthRoutes(mux *http.ServeMux, client pb.AuthServiceClient) {
	h := authHandler{client: client}
	mux.HandleFunc("POST /api/auth/register", h.register)
	mux.HandleFunc("POST /api/auth/login", h.login)
}

func readCredentials(w http.ResponseWriter, r *http.Request) *pb.Credentials {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&req) != nil || decoder.Decode(&struct{}{}) != io.EOF || req.Email == "" || req.Password == "" {
		middleware.WriteError(w, http.StatusBadRequest, "expected JSON with email and password")
		return nil
	}
	return &pb.Credentials{Email: req.Email, Password: req.Password}
}

func (h authHandler) register(w http.ResponseWriter, r *http.Request) {
	req := readCredentials(w, r)
	if req == nil {
		return
	}
	user, err := h.client.Register(r.Context(), req)
	if err != nil {
		writeRPCError(w, err, "registration failed")
		return
	}
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"id": user.GetId(), "email": user.GetEmail()})
}

func (h authHandler) login(w http.ResponseWriter, r *http.Request) {
	req := readCredentials(w, r)
	if req == nil {
		return
	}
	token, err := h.client.Login(r.Context(), req)
	if err != nil {
		writeRPCError(w, err, "login failed")
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"access_token": token.GetAccessToken(),
		"token_type":   "Bearer",
		"expires_in":   token.GetExpiresIn(),
	})
}
