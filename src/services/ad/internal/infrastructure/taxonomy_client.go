package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	taxonomyv1 "github.com/AlirezaIzadi6/Taakht/gen/go/taakht/taxonomy/v1"
)

type neighbourhoodEntry struct {
	cityID string
	active bool
}

// TaxonomyCatalogClient loads categories and neighbourhoods from TaxonomyService at startup
// and serves fast in-memory lookups.
type TaxonomyCatalogClient struct {
	mu             sync.RWMutex
	ready          bool
	categories     map[string]struct{}
	neighbourhoods map[string]neighbourhoodEntry
}

// NewTaxonomyCatalogClient creates an empty TaxonomyCatalogClient.
func NewTaxonomyCatalogClient() *TaxonomyCatalogClient {
	return &TaxonomyCatalogClient{
		categories:     make(map[string]struct{}),
		neighbourhoods: make(map[string]neighbourhoodEntry),
	}
}

// LoadWithRetry connects to addr and loads all categories, cities, and neighbourhoods,
// retrying with backoff until ctx is cancelled or the catalog is loaded.
func (c *TaxonomyCatalogClient) LoadWithRetry(ctx context.Context, addr string, logger *slog.Logger) error {
	const (
		initialBackoff = 500 * time.Millisecond
		maxBackoff     = 5 * time.Second
	)
	backoff := initialBackoff

	for {
		err := c.loadOnce(ctx, addr)
		if err == nil {
			if logger != nil {
				c.mu.RLock()
				cats := len(c.categories)
				nbs := len(c.neighbourhoods)
				c.mu.RUnlock()
				logger.InfoContext(ctx, "taxonomy catalog loaded",
					slog.String("addr", addr),
					slog.Int("categories", cats),
					slog.Int("neighbourhoods", nbs),
				)
			}
			return nil
		}

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if logger != nil {
			logger.WarnContext(ctx, "failed to load taxonomy catalog, retrying",
				slog.String("addr", addr),
				slog.Duration("backoff", backoff),
				slog.Any("error", err),
			)
		}

		timer := time.NewTimer(backoff)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func (c *TaxonomyCatalogClient) loadOnce(ctx context.Context, addr string) error {
	const rpcTimeout = 5 * time.Second

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("dial taxonomy %q: %w", addr, err)
	}
	defer func() {
		_ = conn.Close()
	}()

	client := taxonomyv1.NewTaxonomyServiceClient(conn)

	catCtx, catCancel := context.WithTimeout(ctx, rpcTimeout)
	catResp, err := client.ListCategories(catCtx, &taxonomyv1.ListCategoriesRequest{})
	catCancel()
	if err != nil {
		return fmt.Errorf("list categories: %w", err)
	}

	cityCtx, cityCancel := context.WithTimeout(ctx, rpcTimeout)
	cityResp, err := client.ListCities(cityCtx, &taxonomyv1.ListCitiesRequest{})
	cityCancel()
	if err != nil {
		return fmt.Errorf("list cities: %w", err)
	}

	cats := make(map[string]struct{}, len(catResp.GetCategories()))
	for _, cat := range catResp.GetCategories() {
		if cat.GetId() != "" {
			cats[cat.GetId()] = struct{}{}
		}
	}

	nbs := make(map[string]neighbourhoodEntry)
	for _, city := range cityResp.GetCities() {
		if err := loadCityNeighbourhoods(ctx, client, rpcTimeout, city.GetId(), nbs); err != nil {
			return err
		}
	}

	c.mu.Lock()
	c.categories = cats
	c.neighbourhoods = nbs
	c.ready = true
	c.mu.Unlock()
	return nil
}

func loadCityNeighbourhoods(
	ctx context.Context,
	client taxonomyv1.TaxonomyServiceClient,
	timeout time.Duration,
	cityID string,
	out map[string]neighbourhoodEntry,
) error {
	nbCtx, nbCancel := context.WithTimeout(ctx, timeout)
	nbResp, err := client.ListNeighbourhoods(nbCtx, &taxonomyv1.ListNeighbourhoodsRequest{
		CityId: cityID,
	})
	nbCancel()
	if err != nil {
		return fmt.Errorf("list neighbourhoods for city %q: %w", cityID, err)
	}
	for _, nb := range nbResp.GetNeighbourhoods() {
		if nb.GetId() == "" {
			continue
		}
		nbCityID := nb.GetCityId()
		if nbCityID == "" {
			nbCityID = cityID
		}
		out[nb.GetId()] = neighbourhoodEntry{
			cityID: nbCityID,
			active: nb.GetActive(),
		}
	}
	return nil
}

// Ready reports whether the taxonomy catalog has been successfully loaded.
func (c *TaxonomyCatalogClient) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready
}

// CheckReady returns nil when the catalog is loaded, or an error otherwise (for /readyz).
func (c *TaxonomyCatalogClient) CheckReady(_ context.Context) error {
	if !c.Ready() {
		return errors.New("taxonomy catalog not loaded")
	}
	return nil
}

// CategoryExists reports whether id exists in the loaded category tree.
func (c *TaxonomyCatalogClient) CategoryExists(id string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	_, ok := c.categories[id]
	return ok
}

// LookupNeighbourhood returns the city ID, active flag, and existence for a neighbourhood ID.
func (c *TaxonomyCatalogClient) LookupNeighbourhood(id string) (string, bool, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	entry, ok := c.neighbourhoods[id]
	if !ok {
		return "", false, false
	}
	return entry.cityID, entry.active, true
}
