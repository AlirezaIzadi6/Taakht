package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// Criteria represents the "I want" side of a demo Ad.
type Criteria struct {
	TargetCategoryIDs      []string `json:"target_category_ids,omitempty"`
	TargetNeighbourhoodIDs []string `json:"target_neighbourhood_ids,omitempty"`
	MaxDistanceKm          *int32   `json:"max_distance_km,omitempty"`
}

// DemoAd describes a single Ad to be seeded for a named user.
type DemoAd struct {
	Username        string
	CategoryID      string
	NeighbourhoodID string
	Description     string
	PhotoURLs       []string
	Criteria        *Criteria
}

// Result summarizes how many Ads were created or skipped during seeding.
type Result struct {
	Created int
	Skipped int
}

// Client talks to the Auth and Ad endpoints exposed by the Envoy gateway.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a Client targeting baseURL (for example http://localhost:8080).
func NewClient(baseURL string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: httpClient,
	}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type loginResponse struct {
	AccessToken string `json:"access_token"`
}

type adSummary struct {
	ID              string `json:"id"`
	CategoryID      string `json:"category_id"`
	NeighbourhoodID string `json:"neighbourhood_id"`
	Description     string `json:"description"`
}

type listMyAdsResponse struct {
	Ads []adSummary `json:"ads"`
}

type createAdRequest struct {
	CategoryID      string    `json:"category_id"`
	NeighbourhoodID string    `json:"neighbourhood_id"`
	Description     string    `json:"description,omitempty"`
	PhotoURLs       []string  `json:"photo_urls,omitempty"`
	Criteria        *Criteria `json:"criteria,omitempty"`
}

type createAdResponse struct {
	AdID    string `json:"ad_id"`
	Version int32  `json:"version"`
	State   string `json:"state"`
}

type taxonomyCategory struct {
	ID       string `json:"id"`
	ParentID string `json:"parent_id"`
}

type listCategoriesResponse struct {
	Categories []taxonomyCategory `json:"categories"`
}

type taxonomyNeighbourhood struct {
	ID     string `json:"id"`
	CityID string `json:"city_id"`
	Active bool   `json:"active"`
	Center struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"center"`
}

type listNeighbourhoodsResponse struct {
	Neighbourhoods []taxonomyNeighbourhood `json:"neighbourhoods"`
}

// TaxonomyCatalog holds active neighbourhoods and categories fetched from TaxonomyService.
type TaxonomyCatalog struct {
	LeafCategories   []string
	ParentCategories []string
	TehranActive     []string
	ShirazActive     []string
	TehranHub        []string
	ShirazHub        []string
}

// FetchTaxonomy loads categories and active Tehran/Shiraz neighbourhoods from the gateway.
func (c *Client) FetchTaxonomy(ctx context.Context) (TaxonomyCatalog, error) {
	var catResp listCategoriesResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/taxonomy/categories", "", nil, &catResp); err != nil {
		return TaxonomyCatalog{}, fmt.Errorf("fetch categories: %w", err)
	}

	var thrResp listNeighbourhoodsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/taxonomy/cities/tehran/neighbourhoods", "", nil, &thrResp); err != nil {
		return TaxonomyCatalog{}, fmt.Errorf("fetch tehran neighbourhoods: %w", err)
	}

	var shzResp listNeighbourhoodsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/taxonomy/cities/shiraz/neighbourhoods", "", nil, &shzResp); err != nil {
		return TaxonomyCatalog{}, fmt.Errorf("fetch shiraz neighbourhoods: %w", err)
	}

	return buildTaxonomyCatalog(catResp.Categories, thrResp.Neighbourhoods, shzResp.Neighbourhoods)
}

func buildTaxonomyCatalog(
	cats []taxonomyCategory,
	tehranNbs []taxonomyNeighbourhood,
	shirazNbs []taxonomyNeighbourhood,
) (TaxonomyCatalog, error) {
	hasChild := make(map[string]bool, len(cats))
	for _, cat := range cats {
		if cat.ParentID != "" {
			hasChild[cat.ParentID] = true
		}
	}

	var leaves, parents []string
	for _, cat := range cats {
		if !hasChild[cat.ID] {
			leaves = append(leaves, cat.ID)
		} else if cat.ParentID != "" {
			// Mid-level parent categories (avoid overly broad root categories).
			parents = append(parents, cat.ID)
		}
	}
	slices.Sort(leaves)
	slices.Sort(parents)

	thrActive, thrHub := extractCityPools(tehranNbs, 7)
	shzActive, shzHub := extractCityPools(shirazNbs, 6)

	if len(leaves) == 0 || len(thrActive) == 0 || len(shzActive) == 0 {
		return TaxonomyCatalog{}, fmt.Errorf("incomplete taxonomy catalog (leaves=%d, tehran=%d, shiraz=%d)",
			len(leaves), len(thrActive), len(shzActive))
	}

	return TaxonomyCatalog{
		LeafCategories:   leaves,
		ParentCategories: parents,
		TehranActive:     thrActive,
		ShirazActive:     shzActive,
		TehranHub:        thrHub,
		ShirazHub:        shzHub,
	}, nil
}

func extractCityPools(nbs []taxonomyNeighbourhood, hubSize int) (activeIDs, hubIDs []string) {
	var active []taxonomyNeighbourhood
	var sumLat, sumLon float64
	for _, n := range nbs {
		if !n.Active {
			continue
		}
		active = append(active, n)
		activeIDs = append(activeIDs, n.ID)
		sumLat += n.Center.Latitude
		sumLon += n.Center.Longitude
	}
	if len(active) == 0 {
		return nil, nil
	}
	slices.Sort(activeIDs)

	centerLat := sumLat / float64(len(active))
	centerLon := sumLon / float64(len(active))
	slices.SortFunc(active, func(a, b taxonomyNeighbourhood) int {
		da := approxDistSq(a.Center.Latitude, a.Center.Longitude, centerLat, centerLon)
		db := approxDistSq(b.Center.Latitude, b.Center.Longitude, centerLat, centerLon)
		if da < db {
			return -1
		}
		if da > db {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})

	limit := min(hubSize, len(active))
	hubIDs = make([]string, limit)
	for i := range limit {
		hubIDs[i] = active[i].ID
	}
	slices.Sort(hubIDs)
	return activeIDs, hubIDs
}

func approxDistSq(lat1, lon1, lat2, lon2 float64) float64 {
	cosLat := math.Cos((lat1 + lat2) * 0.5 * math.Pi / 180)
	dLat := lat1 - lat2
	dLon := (lon1 - lon2) * cosLat
	return dLat*dLat + dLon*dLon
}

// Login authenticates a seeded user via POST /v1/auth/login and returns the JWT.
func (c *Client) Login(ctx context.Context, username string) (string, error) {
	var resp loginResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/auth/login", "", loginRequest{
		Username: username,
		Password: "dev",
	}, &resp)
	if err != nil {
		return "", fmt.Errorf("login %q: %w", username, err)
	}
	if resp.AccessToken == "" {
		return "", fmt.Errorf("login %q: empty access_token", username)
	}
	return resp.AccessToken, nil
}

// ListMyAds fetches all Ads owned by the authenticated user.
func (c *Client) ListMyAds(ctx context.Context, token string) ([]adSummary, error) {
	var resp listMyAdsResponse
	if err := c.doJSON(ctx, http.MethodGet, "/v1/ads/mine", token, nil, &resp); err != nil {
		return nil, fmt.Errorf("list my ads: %w", err)
	}
	return resp.Ads, nil
}

// CreateAd creates and publishes an Ad via POST /v1/ads.
func (c *Client) CreateAd(ctx context.Context, token string, ad DemoAd) (createAdResponse, error) {
	var resp createAdResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/ads", token, createAdRequest{
		CategoryID:      ad.CategoryID,
		NeighbourhoodID: ad.NeighbourhoodID,
		Description:     ad.Description,
		PhotoURLs:       ad.PhotoURLs,
		Criteria:        ad.Criteria,
	}, &resp)
	if err != nil {
		return createAdResponse{}, fmt.Errorf("create ad (%s/%s): %w", ad.CategoryID, ad.NeighbourhoodID, err)
	}
	return resp, nil
}

func (c *Client) doJSON(ctx context.Context, method, path, token string, reqBody, respBody any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		payload, err := json.Marshal(reqBody)
		if err != nil {
			return fmt.Errorf("marshal request: %w", err)
		}
		bodyReader = bytes.NewReader(payload)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("http %s %s: %w", method, path, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%s %s returned %d: %s", method, path, resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if respBody != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, respBody); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

type adKey struct {
	categoryID      string
	neighbourhoodID string
	description     string
}

// Seed logs in as each user sequentially and creates any demo Ads that do not already exist.
func Seed(ctx context.Context, client *Client, ads []DemoAd, logger *slog.Logger) (Result, error) {
	return SeedWithWorkers(ctx, client, ads, 1, logger)
}

// SeedWithWorkers logs in as each user using up to workers concurrent goroutines
// and creates any demo Ads that do not already exist.
func SeedWithWorkers(ctx context.Context, client *Client, ads []DemoAd, workers int, logger *slog.Logger) (Result, error) {
	if workers <= 0 {
		workers = 1
	}

	users, byUser := groupAdsByUser(ads)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	jobs := make(chan string, len(users))
	for _, u := range users {
		jobs <- u
	}
	close(jobs)

	var createdTotal atomic.Int64
	var skippedTotal atomic.Int64
	var firstErr error
	var errOnce sync.Once

	var wg sync.WaitGroup
	for range min(workers, max(1, len(users))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			runSeedWorker(ctx, cancel, client, jobs, byUser, logger, &createdTotal, &skippedTotal, &errOnce, &firstErr)
		}()
	}
	wg.Wait()

	return Result{
		Created: int(createdTotal.Load()),
		Skipped: int(skippedTotal.Load()),
	}, firstErr
}

func groupAdsByUser(ads []DemoAd) ([]string, map[string][]DemoAd) {
	var users []string
	byUser := make(map[string][]DemoAd)
	for _, ad := range ads {
		if _, seen := byUser[ad.Username]; !seen {
			users = append(users, ad.Username)
		}
		byUser[ad.Username] = append(byUser[ad.Username], ad)
	}
	return users, byUser
}

func runSeedWorker(
	ctx context.Context,
	cancel context.CancelFunc,
	client *Client,
	jobs <-chan string,
	byUser map[string][]DemoAd,
	logger *slog.Logger,
	createdTotal, skippedTotal *atomic.Int64,
	errOnce *sync.Once,
	firstErr *error,
) {
	for username := range jobs {
		if ctx.Err() != nil {
			return
		}
		c, s, err := seedUser(ctx, client, username, byUser[username], logger)
		if err != nil {
			errOnce.Do(func() {
				*firstErr = err
				cancel()
			})
			return
		}
		createdTotal.Add(int64(c))
		skippedTotal.Add(int64(s))
	}
}

func seedUser(ctx context.Context, client *Client, username string, ads []DemoAd, logger *slog.Logger) (int, int, error) {
	token, err := client.Login(ctx, username)
	if err != nil {
		return 0, 0, err
	}

	existing, err := client.ListMyAds(ctx, token)
	if err != nil {
		return 0, 0, fmt.Errorf("user %q: %w", username, err)
	}
	seen := make(map[adKey]bool, len(existing))
	for _, item := range existing {
		seen[adKey{
			categoryID:      item.CategoryID,
			neighbourhoodID: item.NeighbourhoodID,
			description:     item.Description,
		}] = true
	}

	var createdCount, skippedCount int
	for _, ad := range ads {
		key := adKey{
			categoryID:      ad.CategoryID,
			neighbourhoodID: ad.NeighbourhoodID,
			description:     ad.Description,
		}
		if seen[key] {
			skippedCount++
			continue
		}

		created, err := client.CreateAd(ctx, token, ad)
		if err != nil {
			return createdCount, skippedCount, fmt.Errorf("user %q: %w", username, err)
		}
		seen[key] = true
		createdCount++
		if logger != nil && !strings.HasPrefix(username, "u") {
			logger.InfoContext(ctx, "created named-user ad",
				slog.String("user", username),
				slog.String("ad_id", created.AdID),
				slog.String("category", ad.CategoryID),
				slog.String("neighbourhood", ad.NeighbourhoodID),
			)
		}
	}

	return createdCount, skippedCount, nil
}
