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

func TestGenerateBulkAds_ValidatesConstraintsAndDeterminism(t *testing.T) {
	t.Parallel()

	ads1 := GenerateBulkAds(1000)
	ads2 := GenerateBulkAds(1000)

	if len(ads1) != 1000 {
		t.Fatalf("got %d bulk ads, want 1000", len(ads1))
	}

	tehranSet := make(map[string]bool, len(activeTehranNeighbourhoods))
	for _, id := range activeTehranNeighbourhoods {
		tehranSet[id] = true
	}
	shirazSet := make(map[string]bool, len(activeShirazNeighbourhoods))
	for _, id := range activeShirazNeighbourhoods {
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

	var rawCats []struct {
		ID       string `json:"id"`
		ParentID string `json:"parent_id"`
	}
	if err := json.Unmarshal(catBytes, &rawCats); err != nil {
		t.Fatalf("unmarshal categories: %v", err)
	}
	parentOf := make(map[string]string, len(rawCats))
	for _, c := range rawCats {
		parentOf[c.ID] = c.ParentID
	}

	type nbInfo struct {
		CityID string
		Lat    float64
		Lon    float64
	}
	var rawNbs []struct {
		ID     string `json:"id"`
		CityID string `json:"city_id"`
		Active bool   `json:"active"`
		Center struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"center"`
	}
	if err := json.Unmarshal(nbBytes, &rawNbs); err != nil {
		t.Fatalf("unmarshal neighbourhoods: %v", err)
	}
	nbs := make(map[string]nbInfo, len(rawNbs))
	for _, n := range rawNbs {
		if n.Active {
			nbs[n.ID] = nbInfo{CityID: n.CityID, Lat: n.Center.Latitude, Lon: n.Center.Longitude}
		}
	}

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

	haversineKm := func(a, b nbInfo) float64 {
		const earthRadiusKm = 6371.0
		lat1, lon1 := a.Lat*math.Pi/180, a.Lon*math.Pi/180
		lat2, lon2 := b.Lat*math.Pi/180, b.Lon*math.Pi/180
		dlat, dlon := lat2-lat1, lon2-lon1
		h := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1)*math.Cos(lat2)*math.Sin(dlon/2)*math.Sin(dlon/2)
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
			dist := haversineKm(nbs[candidate.NeighbourhoodID], nbs[target.NeighbourhoodID])
			if dist > float64(*candidate.Criteria.MaxDistanceKm) {
				return false
			}
		}
		return true
	}

	ads := GenerateBulkAds(1000)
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
	if maxMatches > 60 {
		t.Errorf("max_matches=%d exceeds 60", maxMatches)
	}
	if zeroCount == 0 {
		t.Error("expected at least some strict zero-match ads")
	}
	if highCount == 0 {
		t.Error("expected at least some high-match ads (>=15) for MatchBatch and pagination testing")
	}
}
