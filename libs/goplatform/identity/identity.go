package identity

import (
	"context"
	"crypto/subtle"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

const (
	// HeaderUserID is the metadata key carrying the authenticated user or system ID.
	HeaderUserID = "x-user-id"
	// HeaderUserRole is the metadata key carrying the caller's role.
	HeaderUserRole = "x-user-role"
	// HeaderInternalToken is the metadata key carrying the shared secret for system callers (ADR 0010).
	HeaderInternalToken = "x-internal-token"
	// SystemPrefix identifies service-to-service system callers.
	SystemPrefix = "system:"
)

type contextKey struct{}

// Caller represents the authenticated identity extracted from incoming request metadata.
type Caller struct {
	UserID string
	Role   string
}

// IsAuthenticated reports whether the caller has a non-empty UserID.
func (c Caller) IsAuthenticated() bool {
	return c.UserID != ""
}

// IsSystem reports whether the caller represents an internal system identity (system: prefix, case-insensitive).
func (c Caller) IsSystem() bool {
	return hasSystemPrefix(c.UserID)
}

// IsAdmin reports whether the caller holds the admin role.
func (c Caller) IsAdmin() bool {
	return strings.EqualFold(c.Role, "admin")
}

// WithCaller returns a child context carrying the given Caller.
func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, contextKey{}, caller)
}

// FromContext extracts the Caller from ctx, returning false if unauthenticated or absent.
func FromContext(ctx context.Context) (Caller, bool) {
	if ctx == nil {
		return Caller{}, false
	}
	caller, ok := ctx.Value(contextKey{}).(Caller)
	if !ok || !caller.IsAuthenticated() {
		return Caller{}, false
	}
	return caller, true
}

// RequireUser returns the authenticated Caller from ctx or codes.Unauthenticated.
func RequireUser(ctx context.Context) (Caller, error) {
	caller, ok := FromContext(ctx)
	if !ok {
		return Caller{}, status.Error(codes.Unauthenticated, "missing user identity")
	}
	return caller, nil
}

// RequireSystem returns the Caller from ctx if it is a system identity, or codes.PermissionDenied.
func RequireSystem(ctx context.Context) (Caller, error) {
	caller, ok := FromContext(ctx)
	if !ok || !caller.IsSystem() {
		return Caller{}, status.Error(codes.PermissionDenied, "system identity required")
	}
	return caller, nil
}

// UnaryServerInterceptor extracts caller identity from incoming gRPC metadata and enforces
// the ADR 0010 fail-closed shared-secret guard for system: identities.
// Requests without x-user-id are allowed through so handlers can decide via RequireUser/RequireSystem.
func UnaryServerInterceptor(internalToken string) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		md, ok := metadata.FromIncomingContext(ctx)
		if !ok {
			return handler(ctx, req)
		}

		userID := firstMetadataValue(md, HeaderUserID)
		if userID == "" {
			return handler(ctx, req)
		}

		if hasSystemPrefix(userID) {
			token := firstMetadataValue(md, HeaderInternalToken)
			if internalToken == "" || token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(internalToken)) != 1 {
				return nil, status.Error(codes.PermissionDenied, "invalid internal token")
			}
		}

		role := firstMetadataValue(md, HeaderUserRole)
		ctx = WithCaller(ctx, Caller{
			UserID: userID,
			Role:   role,
		})
		return handler(ctx, req)
	}
}

func hasSystemPrefix(userID string) bool {
	return len(userID) >= len(SystemPrefix) && strings.EqualFold(userID[:len(SystemPrefix)], SystemPrefix)
}

func firstMetadataValue(md metadata.MD, key string) string {
	vals := md.Get(key)
	if len(vals) == 0 {
		return ""
	}
	return strings.TrimSpace(vals[0])
}
