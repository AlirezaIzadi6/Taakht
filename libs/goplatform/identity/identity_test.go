package identity_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/identity"
)

func TestCallerMethods(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		caller   identity.Caller
		wantAuth bool
		wantSys  bool
		wantAdm  bool
	}{
		{
			name:     "empty caller",
			caller:   identity.Caller{},
			wantAuth: false,
			wantSys:  false,
			wantAdm:  false,
		},
		{
			name:     "regular user",
			caller:   identity.Caller{UserID: "u0001", Role: "user"},
			wantAuth: true,
			wantSys:  false,
			wantAdm:  false,
		},
		{
			name:     "admin user",
			caller:   identity.Caller{UserID: "u0002", Role: "admin"},
			wantAuth: true,
			wantSys:  false,
			wantAdm:  true,
		},
		{
			name:     "admin user mixed case role",
			caller:   identity.Caller{UserID: "u0002", Role: "Admin"},
			wantAuth: true,
			wantSys:  false,
			wantAdm:  true,
		},
		{
			name:     "system caller lowercase",
			caller:   identity.Caller{UserID: "system:deal"},
			wantAuth: true,
			wantSys:  true,
			wantAdm:  false,
		},
		{
			name:     "system caller uppercase",
			caller:   identity.Caller{UserID: "SYSTEM:matching"},
			wantAuth: true,
			wantSys:  true,
			wantAdm:  false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.caller.IsAuthenticated(); got != tc.wantAuth {
				t.Errorf("IsAuthenticated() = %v, want %v", got, tc.wantAuth)
			}
			if got := tc.caller.IsSystem(); got != tc.wantSys {
				t.Errorf("IsSystem() = %v, want %v", got, tc.wantSys)
			}
			if got := tc.caller.IsAdmin(); got != tc.wantAdm {
				t.Errorf("IsAdmin() = %v, want %v", got, tc.wantAdm)
			}
		})
	}
}

func TestContextHelpers(t *testing.T) {
	t.Parallel()

	t.Run("missing caller", func(t *testing.T) {
		t.Parallel()
		ctx := context.Background()

		if _, ok := identity.FromContext(ctx); ok {
			t.Fatal("expected FromContext to return false on empty context")
		}

		if _, err := identity.RequireUser(ctx); status.Code(err) != codes.Unauthenticated {
			t.Fatalf("RequireUser() code = %v, want %v", status.Code(err), codes.Unauthenticated)
		}

		if _, err := identity.RequireSystem(ctx); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("RequireSystem() code = %v, want %v", status.Code(err), codes.PermissionDenied)
		}
	})

	t.Run("regular user", func(t *testing.T) {
		t.Parallel()
		want := identity.Caller{UserID: "u0001", Role: "user"}
		ctx := identity.WithCaller(context.Background(), want)

		got, ok := identity.FromContext(ctx)
		if !ok || got != want {
			t.Fatalf("FromContext() = (%+v, %v), want (%+v, true)", got, ok, want)
		}

		got, err := identity.RequireUser(ctx)
		if err != nil || got != want {
			t.Fatalf("RequireUser() = (%+v, %v), want (%+v, nil)", got, err, want)
		}

		if _, err := identity.RequireSystem(ctx); status.Code(err) != codes.PermissionDenied {
			t.Fatalf("RequireSystem() code = %v, want %v", status.Code(err), codes.PermissionDenied)
		}
	})

	t.Run("system caller", func(t *testing.T) {
		t.Parallel()
		want := identity.Caller{UserID: "system:deal"}
		ctx := identity.WithCaller(context.Background(), want)

		got, err := identity.RequireSystem(ctx)
		if err != nil || got != want {
			t.Fatalf("RequireSystem() = (%+v, %v), want (%+v, nil)", got, err, want)
		}

		got, err = identity.RequireUser(ctx)
		if err != nil || got != want {
			t.Fatalf("RequireUser() = (%+v, %v), want (%+v, nil)", got, err, want)
		}
	})
}

func TestUnaryServerInterceptor(t *testing.T) {
	t.Parallel()

	const validToken = "super-secret-internal-token"

	tests := []struct {
		name          string
		internalToken string
		md            metadata.MD
		wantCode      codes.Code
		wantCaller    identity.Caller
		wantInCtx     bool
	}{
		{
			name:          "no metadata passes through unauthenticated",
			internalToken: validToken,
			md:            nil,
			wantCode:      codes.OK,
			wantInCtx:     false,
		},
		{
			name:          "missing user id passes through unauthenticated",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserRole, "admin"),
			wantCode:      codes.OK,
			wantInCtx:     false,
		},
		{
			name:          "whitespace user id treated as missing",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "   "),
			wantCode:      codes.OK,
			wantInCtx:     false,
		},
		{
			name:          "valid user id and role trimmed",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "  u0042  ", identity.HeaderUserRole, " admin "),
			wantCode:      codes.OK,
			wantCaller:    identity.Caller{UserID: "u0042", Role: "admin"},
			wantInCtx:     true,
		},
		{
			name:          "system prefix with valid internal token",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "system:deal", identity.HeaderInternalToken, validToken),
			wantCode:      codes.OK,
			wantCaller:    identity.Caller{UserID: "system:deal"},
			wantInCtx:     true,
		},
		{
			name:          "uppercase SYSTEM prefix with valid internal token",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "SYSTEM:deal", identity.HeaderInternalToken, validToken),
			wantCode:      codes.OK,
			wantCaller:    identity.Caller{UserID: "SYSTEM:deal"},
			wantInCtx:     true,
		},
		{
			name:          "system prefix with wrong internal token rejected",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "system:deal", identity.HeaderInternalToken, "wrong-token"),
			wantCode:      codes.PermissionDenied,
		},
		{
			name:          "system prefix with missing internal token rejected",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "system:deal"),
			wantCode:      codes.PermissionDenied,
		},
		{
			name:          "uppercase SYSTEM prefix with missing internal token rejected",
			internalToken: validToken,
			md:            metadata.Pairs(identity.HeaderUserID, "SYSTEM:deal"),
			wantCode:      codes.PermissionDenied,
		},
		{
			name:          "system prefix rejected fail-closed when configured internalToken is empty",
			internalToken: "",
			md:            metadata.Pairs(identity.HeaderUserID, "system:deal", identity.HeaderInternalToken, ""),
			wantCode:      codes.PermissionDenied,
		},
		{
			name:          "system prefix rejected fail-closed when configured internalToken is empty even with header",
			internalToken: "",
			md:            metadata.Pairs(identity.HeaderUserID, "system:deal", identity.HeaderInternalToken, "anything"),
			wantCode:      codes.PermissionDenied,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			interceptor := identity.UnaryServerInterceptor(tc.internalToken)
			ctx := context.Background()
			if tc.md != nil {
				ctx = metadata.NewIncomingContext(ctx, tc.md)
			}

			var handlerCalled bool
			var gotCaller identity.Caller
			var gotInCtx bool

			resp, err := interceptor(ctx, "req", &grpc.UnaryServerInfo{FullMethod: "/test.Svc/Call"}, func(ctx context.Context, req any) (any, error) {
				handlerCalled = true
				gotCaller, gotInCtx = identity.FromContext(ctx)
				return "ok", nil
			})

			if gotCode := status.Code(err); gotCode != tc.wantCode {
				t.Fatalf("status.Code(err) = %v, want %v (err=%v)", gotCode, tc.wantCode, err)
			}

			if tc.wantCode != codes.OK {
				if handlerCalled {
					t.Fatal("handler should not be called when interceptor rejects request")
				}
				return
			}

			if !handlerCalled || resp != "ok" {
				t.Fatalf("expected handler to be called and return ok, got called=%v resp=%v", handlerCalled, resp)
			}
			if gotInCtx != tc.wantInCtx || gotCaller != tc.wantCaller {
				t.Fatalf("caller in ctx = (%+v, %v), want (%+v, %v)", gotCaller, gotInCtx, tc.wantCaller, tc.wantInCtx)
			}
		})
	}
}
