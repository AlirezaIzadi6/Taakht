package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"

	adv1 "github.com/AlirezaIzadi6/Taakht/gen/go/taakht/ad/v1"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/health"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/identity"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/logging"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/postgres"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/api"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/infrastructure"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/migrations"
)

const (
	defaultGRPCAddr         = ":9101"
	defaultHTTPAddr         = ":8101"
	defaultTaxonomyGRPCAddr = ":9201"
	defaultServiceName      = "ad"
	shutdownTimeout         = 5 * time.Second
)

func main() {
	serviceName := envOrDefault("OTEL_SERVICE_NAME", defaultServiceName)
	logger := logging.New(serviceName, os.Getenv("LOG_LEVEL"), os.Stdout)

	if err := run(logger); err != nil {
		logger.Error("ad service exited with error", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	grpcAddr := envOrDefault("GRPC_ADDR", defaultGRPCAddr)
	httpAddr := envOrDefault("HTTP_ADDR", defaultHTTPAddr)
	databaseURL := os.Getenv("DATABASE_URL")
	taxonomyAddr := envOrDefault("TAXONOMY_GRPC_ADDR", defaultTaxonomyGRPCAddr)
	internalToken := os.Getenv("INTERNAL_TOKEN")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.OpenPool(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("open postgres pool: %w", err)
	}
	defer pool.Close()

	if err := postgres.Migrate(ctx, pool, migrations.FS, "."); err != nil {
		return fmt.Errorf("run database migrations: %w", err)
	}

	taxonomyClient := infrastructure.NewTaxonomyCatalogClient()
	var grpcReady atomic.Bool

	httpHandler := health.NewHandler(
		logger,
		health.Check{Name: "postgres", Fn: pool.Ping},
		health.Check{Name: "taxonomy", Fn: taxonomyClient.CheckReady},
		health.Check{
			Name: "grpc",
			Fn: func(_ context.Context) error {
				if !grpcReady.Load() {
					return errors.New("gRPC server not listening yet")
				}
				return nil
			},
		},
	)
	httpServer := health.NewServer(httpAddr, httpHandler)

	errCh := make(chan error, 2)
	go func() {
		logger.InfoContext(ctx, "HTTP health server listening", slog.String("addr", httpAddr))
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	loadDone := make(chan error, 1)
	go func() {
		loadDone <- taxonomyClient.LoadWithRetry(ctx, taxonomyAddr, logger)
	}()

	select {
	case err := <-errCh:
		return err
	case err := <-loadDone:
		if err != nil {
			return fmt.Errorf("load taxonomy catalog: %w", err)
		}
	}

	var lc net.ListenConfig
	grpcLis, err := lc.Listen(ctx, "tcp", grpcAddr)
	if err != nil {
		return fmt.Errorf("listen on gRPC %q: %w", grpcAddr, err)
	}

	repo := infrastructure.NewPostgresAdRepository(pool)
	svc := application.NewService(repo, taxonomyClient, infrastructure.SystemClock{}, infrastructure.UUIDGenerator{})

	grpcServer := grpc.NewServer(
		grpc.ChainUnaryInterceptor(
			logging.RequestIDServerInterceptor(),
			identity.UnaryServerInterceptor(internalToken),
			logging.AccessLogServerInterceptor(logger),
		),
	)
	adv1.RegisterAdServiceServer(grpcServer, api.NewServer(svc, logger))
	reflection.Register(grpcServer)

	grpcReady.Store(true)
	go func() {
		logger.InfoContext(ctx, "gRPC server listening", slog.String("addr", grpcAddr))
		errCh <- grpcServer.Serve(grpcLis)
	}()

	var runErr error
	select {
	case <-ctx.Done():
		logger.Info("shutting down")
	case err := <-errCh:
		runErr = err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	stopped := make(chan struct{})
	go func() {
		grpcServer.GracefulStop()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-shutdownCtx.Done():
		logger.Warn("gRPC graceful stop timed out, forcing stop")
		grpcServer.Stop()
	}

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP server shutdown error", slog.Any("error", err))
	}
	return runErr
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
