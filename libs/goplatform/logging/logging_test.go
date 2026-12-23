package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/identity"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/logging"
)

func TestNewLoggerFormatAndContextFields(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := logging.New("ad", "info", &buf)

	ctx := logging.WithRequestID(context.Background(), "req-123")
	ctx = identity.WithCaller(ctx, identity.Caller{UserID: "u0001", Role: "user"})

	logger.InfoContext(ctx, "ad created", slog.String("ad_id", "a1"))

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("expected valid JSON log line, got %q: %v", buf.String(), err)
	}

	tsRaw, ok := entry["ts"].(string)
	if !ok || tsRaw == "" {
		t.Fatalf("expected non-empty ts string, got %v", entry["ts"])
	}
	if _, err := time.Parse(time.RFC3339Nano, tsRaw); err != nil {
		t.Fatalf("expected ts in RFC3339Nano, got %q: %v", tsRaw, err)
	}

	if got := entry["level"]; got != "info" {
		t.Errorf("level = %v, want info", got)
	}
	if got := entry["service"]; got != "ad" {
		t.Errorf("service = %v, want ad", got)
	}
	if got := entry["msg"]; got != "ad created" {
		t.Errorf("msg = %v, want 'ad created'", got)
	}
	if got := entry["request_id"]; got != "req-123" {
		t.Errorf("request_id = %v, want req-123", got)
	}
	if got := entry["user_id"]; got != "u0001" {
		t.Errorf("user_id = %v, want u0001", got)
	}
	if got := entry["ad_id"]; got != "a1" {
		t.Errorf("ad_id = %v, want a1", got)
	}
}

func TestNewLoggerLevelFiltering(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		level     string
		wantDebug bool
		wantInfo  bool
		wantWarn  bool
		wantError bool
	}{
		{name: "debug", level: "debug", wantDebug: true, wantInfo: true, wantWarn: true, wantError: true},
		{name: "info", level: "info", wantDebug: false, wantInfo: true, wantWarn: true, wantError: true},
		{name: "warn", level: "WARN", wantDebug: false, wantInfo: false, wantWarn: true, wantError: true},
		{name: "error", level: "error", wantDebug: false, wantInfo: false, wantWarn: false, wantError: true},
		{name: "default on invalid", level: "unknown", wantDebug: false, wantInfo: true, wantWarn: true, wantError: true},
		{name: "default on empty", level: "", wantDebug: false, wantInfo: true, wantWarn: true, wantError: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer
			logger := logging.New("ad", tc.level, &buf)
			ctx := context.Background()

			logger.DebugContext(ctx, "d")
			logger.InfoContext(ctx, "i")
			logger.WarnContext(ctx, "w")
			logger.ErrorContext(ctx, "e")

			lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
			levels := make(map[string]bool)
			for _, line := range lines {
				if line == "" {
					continue
				}
				var entry map[string]any
				if err := json.Unmarshal([]byte(line), &entry); err != nil {
					t.Fatalf("invalid json %q: %v", line, err)
				}
				lvl, _ := entry["level"].(string)
				levels[lvl] = true
			}

			if levels["debug"] != tc.wantDebug {
				t.Errorf("debug logged = %v, want %v", levels["debug"], tc.wantDebug)
			}
			if levels["info"] != tc.wantInfo {
				t.Errorf("info logged = %v, want %v", levels["info"], tc.wantInfo)
			}
			if levels["warn"] != tc.wantWarn {
				t.Errorf("warn logged = %v, want %v", levels["warn"], tc.wantWarn)
			}
			if levels["error"] != tc.wantError {
				t.Errorf("error logged = %v, want %v", levels["error"], tc.wantError)
			}
		})
	}
}

func TestRequestIDServerInterceptor(t *testing.T) {
	t.Parallel()

	interceptor := logging.RequestIDServerInterceptor()

	t.Run("preserves existing request id", func(t *testing.T) {
		t.Parallel()
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(logging.HeaderRequestID, "  req-abc-123  "))

		var gotID string
		_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test/Call"}, func(ctx context.Context, req any) (any, error) {
			gotID = logging.RequestIDFromContext(ctx)
			return nil, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotID != "req-abc-123" {
			t.Fatalf("request_id = %q, want req-abc-123", gotID)
		}
	})

	t.Run("generates UUID when missing or empty", func(t *testing.T) {
		t.Parallel()
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(logging.HeaderRequestID, "   "))

		var gotID string
		_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/test/Call"}, func(ctx context.Context, req any) (any, error) {
			gotID = logging.RequestIDFromContext(ctx)
			return nil, nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if _, err := uuid.Parse(gotID); err != nil {
			t.Fatalf("expected valid UUID, got %q: %v", gotID, err)
		}
	})
}

func TestAccessLogServerInterceptor(t *testing.T) {
	t.Parallel()

	t.Run("logs OK call at info with context fields", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		logger := logging.New("ad", "info", &buf)
		interceptor := logging.AccessLogServerInterceptor(logger)

		ctx := logging.WithRequestID(context.Background(), "req-999")
		ctx = identity.WithCaller(ctx, identity.Caller{UserID: "u0007"})

		_, err := interceptor(ctx, "req", &grpc.UnaryServerInfo{FullMethod: "/taakht.ad.v1.AdService/CreateAd"}, func(ctx context.Context, req any) (any, error) {
			return "resp", nil
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("invalid json %q: %v", buf.String(), err)
		}

		if entry["level"] != "info" {
			t.Errorf("level = %v, want info", entry["level"])
		}
		if entry["method"] != "/taakht.ad.v1.AdService/CreateAd" {
			t.Errorf("method = %v, want /taakht.ad.v1.AdService/CreateAd", entry["method"])
		}
		if entry["code"] != codes.OK.String() {
			t.Errorf("code = %v, want OK", entry["code"])
		}
		if _, ok := entry["duration_ms"].(float64); !ok {
			t.Errorf("expected numeric duration_ms, got %T (%v)", entry["duration_ms"], entry["duration_ms"])
		}
		if entry["request_id"] != "req-999" {
			t.Errorf("request_id = %v, want req-999", entry["request_id"])
		}
		if entry["user_id"] != "u0007" {
			t.Errorf("user_id = %v, want u0007", entry["user_id"])
		}
	})

	t.Run("logs internal error at error level", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		logger := logging.New("ad", "info", &buf)
		interceptor := logging.AccessLogServerInterceptor(logger)

		_, err := interceptor(context.Background(), "req", &grpc.UnaryServerInfo{FullMethod: "/test/Fail"}, func(ctx context.Context, req any) (any, error) {
			return nil, status.Error(codes.Internal, "boom")
		})
		if !errors.Is(err, status.Error(codes.Internal, "boom")) && status.Code(err) != codes.Internal {
			t.Fatalf("unexpected error: %v", err)
		}

		var entry map[string]any
		if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
			t.Fatalf("invalid json %q: %v", buf.String(), err)
		}
		if entry["level"] != "error" {
			t.Errorf("level = %v, want error", entry["level"])
		}
		if entry["code"] != codes.Internal.String() {
			t.Errorf("code = %v, want Internal", entry["code"])
		}
	})
}
