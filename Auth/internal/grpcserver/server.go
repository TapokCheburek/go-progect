package grpcserver

import (
	"context"
	"errors"

	pb "Auth/auth/v1"
	"Auth/internal/domain"
	"Auth/internal/service"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedAuthServiceServer
	auth *service.Auth
}

func New(auth *service.Auth) *Server {
	return &Server{auth: auth}
}

func (s *Server) Register(ctx context.Context, req *pb.Credentials) (*pb.User, error) {
	user, err := s.auth.Register(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.User{Id: user.ID, Email: user.Email}, nil
}

func (s *Server) Login(ctx context.Context, req *pb.Credentials) (*pb.AccessToken, error) {
	token, expiresIn, err := s.auth.Login(ctx, req.GetEmail(), req.GetPassword())
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.AccessToken{AccessToken: token, ExpiresIn: expiresIn}, nil
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInvalidEmail), errors.Is(err, domain.ErrInvalidPassword):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, domain.ErrEmailTaken):
		return status.Error(codes.AlreadyExists, domain.ErrEmailTaken.Error())
	case errors.Is(err, domain.ErrInvalidCredentials):
		return status.Error(codes.Unauthenticated, domain.ErrInvalidCredentials.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "authentication service error")
	}
}
