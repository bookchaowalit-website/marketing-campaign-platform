package grpc

import (
	"context"
	"errors"
	"strings"

	"github.com/bookmarketing/marketing-saas/api-go/internal/application/service"
	"github.com/bookmarketing/marketing-saas/api-go/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type organizationKey struct{}

// organizationID returns the caller's organization, set by authenticate. It is
// empty, which matches no row, when the interceptor did not run.
func organizationID(ctx context.Context) string {
	id, _ := ctx.Value(organizationKey{}).(string)
	return id
}

// authenticate applies the rules of the HTTP middleware to a gRPC call: a valid
// bearer token that is not revoked, and an organization from the membership
// table.
func (s *GRPCServer) authenticate(ctx context.Context) (context.Context, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	values := md.Get("authorization")
	if len(values) != 1 || !strings.HasPrefix(values[0], "Bearer ") {
		return nil, status.Error(codes.Unauthenticated, "bearer token required")
	}
	token := strings.TrimPrefix(values[0], "Bearer ")
	if s.authService.IsTokenBlacklisted(token) {
		return nil, status.Error(codes.Unauthenticated, "token has been revoked")
	}
	claims, err := s.authService.ValidateToken(token)
	if err != nil {
		return nil, status.Error(codes.Unauthenticated, "invalid or expired token")
	}

	organization, err := s.authService.ResolveOrganization(ctx, claims)
	if errors.Is(err, service.ErrTokenRevoked) {
		return nil, status.Error(codes.Unauthenticated, "token has been revoked")
	}
	if errors.Is(err, domain.ErrNoOrganization) {
		return nil, status.Error(codes.PermissionDenied, "no active organization")
	}
	if err != nil {
		return nil, status.Error(codes.Internal, "could not resolve organization")
	}
	return context.WithValue(ctx, organizationKey{}, organization), nil
}

func (s *GRPCServer) authenticateUnary(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	ctx, err := s.authenticate(ctx)
	if err != nil {
		return nil, err
	}
	return handler(ctx, req)
}

func (s *GRPCServer) authenticateStream(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {
	ctx, err := s.authenticate(stream.Context())
	if err != nil {
		return err
	}
	return handler(srv, &authenticatedStream{ServerStream: stream, ctx: ctx})
}

// authenticatedStream carries the context that holds the organization.
type authenticatedStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *authenticatedStream) Context() context.Context { return s.ctx }
