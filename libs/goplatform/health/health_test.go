package health_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/health"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/logging"
)

func TestHealthzAlwaysOK(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := logging.New("ad", "info", &buf)
	h := health.NewHandler(logger, health.Check{
		Name: "failing-dep",
		Fn: func(context.Context) error {
			return errors.New("down")
		},
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadyzSuccess(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := logging.New("ad", "info", &buf)
	h := health.NewHandler(logger,
		health.Check{Name: "db", Fn: func(context.Context) error { return nil }},
		health.Check{Name: "kafka", Fn: func(context.Context) error { return nil }},
	)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET /readyz status = %d, want %d", rec.Code, http.StatusOK)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected no logs on healthy readyz, got %q", buf.String())
	}
}

func TestReadyzFailureLogsWarnNeverError(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := logging.New("ad", "info", &buf)
	h := health.NewHandler(logger,
		health.Check{Name: "db", Fn: func(context.Context) error { return errors.New("connection refused") }},
	)

	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}

	line := strings.TrimSpace(buf.String())
	if line == "" {
		t.Fatal("expected warn log on readiness failure")
	}

	var entry map[string]any
	if err := json.Unmarshal([]byte(line), &entry); err != nil {
		t.Fatalf("invalid json %q: %v", line, err)
	}
	if entry["level"] != "warn" {
		t.Fatalf("log level = %v, want warn (never error)", entry["level"])
	}
}

func TestReadyzEnforcesTwoSecondTimeout(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := logging.New("ad", "info", &buf)

	var observedDeadline bool
	var observedRemaining time.Duration

	h := health.NewHandler(logger, health.Check{
		Name: "slow",
		Fn: func(ctx context.Context) error {
			deadline, ok := ctx.Deadline()
			observedDeadline = ok
			observedRemaining = time.Until(deadline)
			<-ctx.Done()
			return ctx.Err()
		},
	})

	start := time.Now()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/readyz", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /readyz status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if !observedDeadline {
		t.Fatal("expected check context to have a deadline")
	}
	if observedRemaining > 2*time.Second || observedRemaining < 1500*time.Millisecond {
		t.Fatalf("expected ~2s timeout on check context, got %v", observedRemaining)
	}
	if elapsed < 1900*time.Millisecond || elapsed > 3*time.Second {
		t.Fatalf("expected readyz to time out around 2s, took %v", elapsed)
	}
}

func TestNewServerSetsReadHeaderTimeout(t *testing.T) {
	t.Parallel()

	srv := health.NewServer(":8101", http.NewServeMux())
	if srv.Addr != ":8101" {
		t.Errorf("Addr = %q, want :8101", srv.Addr)
	}
	if srv.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v, want 5s", srv.ReadHeaderTimeout)
	}
	if srv.Handler == nil {
		t.Error("expected non-nil Handler")
	}
}
