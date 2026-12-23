package health

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

const (
	checkTimeout      = 2 * time.Second
	readHeaderTimeout = 5 * time.Second
)

// Check defines a named readiness probe.
type Check struct {
	Name string
	Fn   func(context.Context) error
}

// NewHandler returns an HTTP handler exposing GET /healthz (always 200 OK)
// and GET /readyz (runs each check with a 2s timeout, logging failures at Warn).
func NewHandler(logger *slog.Logger, checks ...Check) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		for _, c := range checks {
			if c.Fn == nil {
				continue
			}
			if err := runCheck(r.Context(), c.Fn); err != nil {
				if logger != nil {
					logger.WarnContext(r.Context(), "readiness check failed",
						slog.String("check", c.Name),
						slog.Any("error", err),
					)
				}
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})

	return mux
}

func runCheck(ctx context.Context, fn func(context.Context) error) error {
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	return fn(checkCtx)
}

// NewServer constructs an *http.Server with ReadHeaderTimeout set to 5s.
func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
	}
}
