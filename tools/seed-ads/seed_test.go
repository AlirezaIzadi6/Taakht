package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSeed_CreatesAllAdsOnEmptyDB(t *testing.T) {
	t.Parallel()

	var logins []string
	var created []map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/auth/login":
			var req struct {
				Username string `json:"username"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Fatalf("decode login: %v", err)
			}
			logins = append(logins, req.Username)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{
				"access_token": "tok-" + req.Username,
			})

		case r.Method == http.MethodGet && r.URL.Path == "/v1/ads/mine":
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer tok-") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ads": []any{}})

		case r.Method == http.MethodPost && r.URL.Path == "/v1/ads":
			auth := r.Header.Get("Authorization")
			if !strings.HasPrefix(auth, "Bearer tok-") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create ad: %v", err)
			}
			body["_user"] = strings.TrimPrefix(auth, "Bearer tok-")
			created = append(created, body)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ad_id":   "ad-123",
				"version": 1,
				"state":   "AD_STATE_PUBLISHED",
			})

		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	dist := int32(5)
	ads := []DemoAd{
		{
			Username:        "ali",
			CategoryID:      "book-student-literature",
			NeighbourhoodID: "thr-amir-abad",
			Description:     "کتاب رمان کلاسیک",
			Criteria: &Criteria{
				TargetCategoryIDs:      []string{"pot-kettle"},
				TargetNeighbourhoodIDs: []string{"thr-fatemi"},
				MaxDistanceKm:          &dist,
			},
		},
		{
			Username:        "ali",
			CategoryID:      "camping-outdoor",
			NeighbourhoodID: "thr-fatemi",
			Description:     "چادر مسافرتی دو نفره",
		},
		{
			Username:        "sara",
			CategoryID:      "pot-kettle",
			NeighbourhoodID: "shz-afif-abad",
			Description:     "کتری برقی سالم",
		},
	}

	client := NewClient(srv.URL, srv.Client())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	res, err := Seed(context.Background(), client, ads, logger)
	if err != nil {
		t.Fatalf("Seed returned error: %v", err)
	}

	if res.Created != 3 || res.Skipped != 0 {
		t.Fatalf("got Created=%d Skipped=%d, want Created=3 Skipped=0", res.Created, res.Skipped)
	}
	if !slices.Equal(logins, []string{"ali", "sara"}) {
		t.Fatalf("got logins=%v, want [ali sara]", logins)
	}
	if len(created) != 3 {
		t.Fatalf("got %d created requests, want 3", len(created))
	}
	if created[0]["_user"] != "ali" || created[2]["_user"] != "sara" {
		t.Fatalf("unexpected users in created requests: %+v", created)
	}
}

func TestSeed_SkipsExistingAdsIdempotently(t *testing.T) {
	t.Parallel()

	var createCount int

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/auth/login":
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "tok-ali"})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/ads/mine":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ads": []map[string]any{
					{
						"id":               "existing-1",
						"category_id":      "book-student-literature",
						"neighbourhood_id": "thr-amir-abad",
						"description":      "کتاب رمان کلاسیک",
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/ads":
			createCount++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ad_id":   "ad-new",
				"version": 1,
				"state":   "AD_STATE_PUBLISHED",
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	ads := []DemoAd{
		{
			Username:        "ali",
			CategoryID:      "book-student-literature",
			NeighbourhoodID: "thr-amir-abad",
			Description:     "کتاب رمان کلاسیک",
		},
		{
			Username:        "ali",
			CategoryID:      "camping-outdoor",
			NeighbourhoodID: "thr-fatemi",
			Description:     "کیسه خواب کوهنوردی",
		},
	}

	client := NewClient(srv.URL, srv.Client())
	res, err := Seed(context.Background(), client, ads, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("Seed returned error: %v", err)
	}
	if res.Created != 1 || res.Skipped != 1 {
		t.Fatalf("got Created=%d Skipped=%d, want Created=1 Skipped=1", res.Created, res.Skipped)
	}
	if createCount != 1 {
		t.Fatalf("got createCount=%d, want 1", createCount)
	}
}

func TestSeed_ReturnsErrorOnHTTPError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream unavailable"))
	}))
	defer srv.Close()

	ads := []DemoAd{{
		Username:        "ali",
		CategoryID:      "pot-kettle",
		NeighbourhoodID: "thr-amir-abad",
		Description:     "کتری",
	}}

	client := NewClient(srv.URL, srv.Client())
	_, err := Seed(context.Background(), client, ads, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err == nil {
		t.Fatal("expected error on 502 response, got nil")
	}
}

func TestDefaultDemoAds_ValidatesConstraints(t *testing.T) {
	t.Parallel()

	ads := DefaultDemoAds()
	if len(ads) < 9 {
		t.Fatalf("expected at least 9 demo ads, got %d", len(ads))
	}

	users := make(map[string]bool)
	categories := make(map[string]bool)
	neighbourhoods := make(map[string]bool)

	for i, ad := range ads {
		if ad.Username == "" || ad.Username == "admin" {
			t.Errorf("ad[%d]: invalid username %q", i, ad.Username)
		}
		if ad.CategoryID == "" {
			t.Errorf("ad[%d]: empty CategoryID", i)
		}
		if ad.NeighbourhoodID == "" {
			t.Errorf("ad[%d]: empty NeighbourhoodID", i)
		}
		if len([]rune(ad.Description)) > 2000 {
			t.Errorf("ad[%d]: description exceeds 2000 chars", i)
		}
		if ad.Criteria != nil {
			if len(ad.Criteria.TargetCategoryIDs) > 10 {
				t.Errorf("ad[%d]: too many target categories (%d)", i, len(ad.Criteria.TargetCategoryIDs))
			}
			if len(ad.Criteria.TargetNeighbourhoodIDs) > 30 {
				t.Errorf("ad[%d]: too many target neighbourhoods (%d)", i, len(ad.Criteria.TargetNeighbourhoodIDs))
			}
			if ad.Criteria.MaxDistanceKm != nil {
				d := *ad.Criteria.MaxDistanceKm
				if d != 2 && d != 5 && d != 10 {
					t.Errorf("ad[%d]: invalid MaxDistanceKm %d", i, d)
				}
			}
		}

		users[ad.Username] = true
		categories[ad.CategoryID] = true
		neighbourhoods[ad.NeighbourhoodID] = true
	}

	if len(users) < 9 {
		t.Errorf("expected all 9 named users represented, got %d", len(users))
	}
	if len(categories) < 5 {
		t.Errorf("expected diverse categories, got %d", len(categories))
	}
	if len(neighbourhoods) < 5 {
		t.Errorf("expected diverse neighbourhoods, got %d", len(neighbourhoods))
	}
}

func loadTestCatalog(t *testing.T) (TaxonomyCatalog, map[string]string, map[string]struct {
	CityID string
	Lat    float64
	Lon    float64
},
) {
	t.Helper()

	catsPath := filepath.Join("..", "..", "src", "mocks", "taxonomy", "data", "categories.json")
	nbsPath := filepath.Join("..", "..", "src", "mocks", "taxonomy", "data", "neighbourhoods.json")

	catBytes, err := os.ReadFile(catsPath)
	if err != nil {
		t.Fatalf("read categories.json: %v", err)
	}
	nbBytes, err := os.ReadFile(nbsPath)
	if err != nil {
		t.Fatalf("read neighbourhoods.json: %v", err)
	}

	var cats []taxonomyCategory
	if err := json.Unmarshal(catBytes, &cats); err != nil {
		t.Fatalf("unmarshal categories: %v", err)
	}
	var allNbs []taxonomyNeighbourhood
	if err := json.Unmarshal(nbBytes, &allNbs); err != nil {
		t.Fatalf("unmarshal neighbourhoods: %v", err)
	}

	var thrNbs, shzNbs []taxonomyNeighbourhood
	nbMap := make(map[string]struct {
		CityID string
		Lat    float64
		Lon    float64
	}, len(allNbs))
	for _, n := range allNbs {
		switch n.CityID {
		case "tehran":
			thrNbs = append(thrNbs, n)
		case "shiraz":
			shzNbs = append(shzNbs, n)
		}
		if n.Active {
			nbMap[n.ID] = struct {
				CityID string
				Lat    float64
				Lon    float64
			}{CityID: n.CityID, Lat: n.Center.Latitude, Lon: n.Center.Longitude}
		}
	}

	catalog, err := buildTaxonomyCatalog(cats, thrNbs, shzNbs)
	if err != nil {
		t.Fatalf("buildTaxonomyCatalog: %v", err)
	}

	parentOf := make(map[string]string, len(cats))
	for _, c := range cats {
		parentOf[c.ID] = c.ParentID
	}
	return catalog, parentOf, nbMap
}

func TestFetchTaxonomy_FiltersActiveAndDerivesHubs(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/taxonomy/categories":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"categories": []map[string]string{
					{"id": "root", "parent_id": ""},
					{"id": "mid", "parent_id": "root"},
					{"id": "leaf-a", "parent_id": "mid"},
					{"id": "leaf-b", "parent_id": "mid"},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/taxonomy/cities/tehran/neighbourhoods":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"neighbourhoods": []map[string]any{
					{"id": "thr-active-1", "city_id": "tehran", "active": true, "center": map[string]float64{"latitude": 35.7, "longitude": 51.4}},
					{"id": "thr-inactive", "city_id": "tehran", "active": false, "center": map[string]float64{"latitude": 35.6, "longitude": 51.4}},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/taxonomy/cities/shiraz/neighbourhoods":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"neighbourhoods": []map[string]any{
					{"id": "shz-active-1", "city_id": "shiraz", "active": true, "center": map[string]float64{"latitude": 29.6, "longitude": 52.5}},
				},
			})
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer srv.Close()

	catalog, err := NewClient(srv.URL, srv.Client()).FetchTaxonomy(context.Background())
	if err != nil {
		t.Fatalf("FetchTaxonomy error: %v", err)
	}
	if !slices.Equal(catalog.LeafCategories, []string{"leaf-a", "leaf-b"}) {
		t.Fatalf("unexpected leaves: %v", catalog.LeafCategories)
	}
	if !slices.Equal(catalog.ParentCategories, []string{"mid"}) {
		t.Fatalf("unexpected parents: %v", catalog.ParentCategories)
	}
	if !slices.Equal(catalog.TehranActive, []string{"thr-active-1"}) {
		t.Fatalf("unexpected tehran active: %v", catalog.TehranActive)
	}
	if !slices.Equal(catalog.ShirazActive, []string{"shz-active-1"}) {
		t.Fatalf("unexpected shiraz active: %v", catalog.ShirazActive)
	}
}

func TestGenerateBulkAds_ValidatesConstraintsAndDeterminism(t *testing.T) {
	t.Parallel()

	catalog, _, _ := loadTestCatalog(t)
	ads1 := GenerateBulkAds(1000, catalog)
	ads2 := GenerateBulkAds(1000, catalog)

	if len(ads1) != 1000 {
		t.Fatalf("got %d bulk ads, want 1000", len(ads1))
	}

	tehranSet := make(map[string]bool, len(catalog.TehranActive))
	for _, id := range catalog.TehranActive {
		tehranSet[id] = true
	}
	shirazSet := make(map[string]bool, len(catalog.ShirazActive))
	for _, id := range catalog.ShirazActive {
		shirazSet[id] = true
	}

	for i, ad := range ads1 {
		if ad.Username != ads2[i].Username || ad.CategoryID != ads2[i].CategoryID || ad.NeighbourhoodID != ads2[i].NeighbourhoodID || ad.Description != ads2[i].Description {
			t.Fatalf("bulk generation not deterministic at index %d", i)
		}
		if !strings.HasPrefix(ad.Username, "u") {
			t.Errorf("ad[%d]: expected generated user uXXXX, got %q", i, ad.Username)
		}
		isTehran := tehranSet[ad.NeighbourhoodID]
		isShiraz := shirazSet[ad.NeighbourhoodID]
		if !isTehran && !isShiraz {
			t.Errorf("ad[%d]: unknown or inactive neighbourhood %q", i, ad.NeighbourhoodID)
		}
		if ad.Criteria != nil {
			for _, tid := range ad.Criteria.TargetNeighbourhoodIDs {
				if isTehran && !tehranSet[tid] {
					t.Errorf("ad[%d]: target neighbourhood %q not in Tehran", i, tid)
				}
				if isShiraz && !shirazSet[tid] {
					t.Errorf("ad[%d]: target neighbourhood %q not in Shiraz", i, tid)
				}
			}
			if ad.Criteria.MaxDistanceKm != nil {
				d := *ad.Criteria.MaxDistanceKm
				if d != 2 && d != 5 && d != 10 {
					t.Errorf("ad[%d]: invalid MaxDistanceKm %d", i, d)
				}
			}
		}
	}
}

func TestGenerateBulkAds_MatchDistribution(t *testing.T) {
	t.Parallel()

	catalog, parentOf, nbs := loadTestCatalog(t)

	categoryFits := func(have string, targets []string) bool {
		if len(targets) == 0 {
			return true
		}
		for _, target := range targets {
			for cur := have; cur != ""; cur = parentOf[cur] {
				if cur == target {
					return true
				}
			}
		}
		return false
	}

	haversineKm := func(lat1, lon1, lat2, lon2 float64) float64 {
		const earthRadiusKm = 6371.0
		rLat1, rLon1 := lat1*math.Pi/180, lon1*math.Pi/180
		rLat2, rLon2 := lat2*math.Pi/180, lon2*math.Pi/180
		dlat, dlon := rLat2-rLat1, rLon2-rLon1
		h := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(rLat1)*math.Cos(rLat2)*math.Sin(dlon/2)*math.Sin(dlon/2)
		return 2 * earthRadiusKm * math.Asin(math.Sqrt(h))
	}

	oneWayFits := func(candidate, target DemoAd) bool {
		if candidate.Criteria == nil {
			return true
		}
		if !categoryFits(target.CategoryID, candidate.Criteria.TargetCategoryIDs) {
			return false
		}
		if len(candidate.Criteria.TargetNeighbourhoodIDs) > 0 && !slices.Contains(candidate.Criteria.TargetNeighbourhoodIDs, target.NeighbourhoodID) {
			return false
		}
		if candidate.Criteria.MaxDistanceKm != nil {
			a, b := nbs[candidate.NeighbourhoodID], nbs[target.NeighbourhoodID]
			if haversineKm(a.Lat, a.Lon, b.Lat, b.Lon) > float64(*candidate.Criteria.MaxDistanceKm) {
				return false
			}
		}
		return true
	}

	ads := GenerateBulkAds(1000, catalog)
	matchCounts := make([]int, len(ads))
	totalPairs := 0

	for i := range ads {
		for j := i + 1; j < len(ads); j++ {
			if ads[i].Username == ads[j].Username {
				continue
			}
			if nbs[ads[i].NeighbourhoodID].CityID != nbs[ads[j].NeighbourhoodID].CityID {
				continue
			}
			if oneWayFits(ads[i], ads[j]) && oneWayFits(ads[j], ads[i]) {
				matchCounts[i]++
				matchCounts[j]++
				totalPairs++
			}
		}
	}

	var maxMatches, zeroCount, highCount int
	sumMatches := 0
	for _, c := range matchCounts {
		sumMatches += c
		if c > maxMatches {
			maxMatches = c
		}
		if c == 0 {
			zeroCount++
		}
		if c >= 15 {
			highCount++
		}
	}
	avgMatches := float64(sumMatches) / float64(len(ads))

	t.Logf("seed match stats (1000 ads): total_pairs=%d avg_matches=%.2f max_matches=%d zero_matches=%d high_matches(>=15)=%d",
		totalPairs, avgMatches, maxMatches, zeroCount, highCount)

	if avgMatches < 1.5 || avgMatches > 15.0 {
		t.Errorf("avg_matches=%.2f outside [1.5, 15.0]", avgMatches)
	}
	if maxMatches > 80 {
		t.Errorf("max_matches=%d exceeds 80", maxMatches)
	}
	if zeroCount == 0 {
		t.Error("expected at least some strict zero-match ads")
	}
	if highCount == 0 {
		t.Error("expected at least some high-match ads (>=15) for MatchBatch and pagination testing")
	}
}
