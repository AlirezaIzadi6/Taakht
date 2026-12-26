package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	defaultGateway := os.Getenv("GATEWAY_URL")
	if defaultGateway == "" {
		defaultGateway = "http://localhost:8080"
	}

	gatewayURL := flag.String("gateway", defaultGateway, "Envoy gateway base URL")
	bulkCount := flag.Int("bulk", 1000, "number of bulk ads to seed across generated users (u0001..)")
	workers := flag.Int("workers", 16, "concurrent user workers")
	timeout := flag.Duration("timeout", 2*time.Minute, "overall seed timeout")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(*gatewayURL, *bulkCount, *workers, *timeout, logger); err != nil {
		logger.Error("seed failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(gatewayURL string, bulkCount, workers int, timeout time.Duration, logger *slog.Logger) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	httpClient := &http.Client{Timeout: 10 * time.Second}
	client := NewClient(gatewayURL, httpClient)

	var catalog TaxonomyCatalog
	if bulkCount > 0 {
		var err error
		catalog, err = client.FetchTaxonomy(ctx)
		if err != nil {
			return err
		}
	}

	ads := AllDemoAds(bulkCount, catalog)
	result, err := SeedWithWorkers(ctx, client, ads, workers, logger)
	if err != nil {
		return err
	}

	logger.Info("seed completed",
		slog.Int("total", len(ads)),
		slog.Int("created", result.Created),
		slog.Int("skipped", result.Skipped),
	)
	return nil
}
