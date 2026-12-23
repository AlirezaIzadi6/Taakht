package domain_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

func validParams() domain.NewAdParams {
	return domain.NewAdParams{
		ID:              uuid.MustParse("11111111-1111-1111-1111-111111111111"),
		OwnerID:         "u0001",
		CategoryID:      "electronics",
		NeighbourhoodID: "tehran-vanak",
		CityID:          "tehran",
		Now:             time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
	}
}

func assertHasViolation(t *testing.T, err error, wantCode domain.ViolationCode, wantIndex int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected validation error %q, got nil", wantCode)
	}
	var verr *domain.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected *domain.ValidationError, got %T: %v", err, err)
	}
	for _, v := range verr.Violations {
		if v.Code == wantCode && v.Index == wantIndex {
			return
		}
	}
	t.Fatalf("expected violation (%q, %d), got %+v", wantCode, wantIndex, verr.Violations)
}

func TestNewAd_MinimalValid(t *testing.T) {
	p := validParams()
	ad, err := domain.NewAd(p)
	if err != nil {
		t.Fatalf("NewAd() unexpected error: %v", err)
	}

	if ad.ID != p.ID {
		t.Errorf("ID = %v, want %v", ad.ID, p.ID)
	}
	if ad.OwnerID != p.OwnerID {
		t.Errorf("OwnerID = %q, want %q", ad.OwnerID, p.OwnerID)
	}
	if ad.State != domain.AdStatePublished {
		t.Errorf("State = %q, want %q", ad.State, domain.AdStatePublished)
	}
	if ad.CurrentVersion != 1 {
		t.Errorf("CurrentVersion = %d, want 1", ad.CurrentVersion)
	}
	if ad.PreviousState != nil {
		t.Errorf("PreviousState = %v, want nil", ad.PreviousState)
	}
	if ad.LockedBySwapID != nil {
		t.Errorf("LockedBySwapID = %v, want nil", ad.LockedBySwapID)
	}
	if !ad.CreatedAt.Equal(p.Now) || !ad.UpdatedAt.Equal(p.Now) {
		t.Errorf("timestamps = (%v, %v), want %v", ad.CreatedAt, ad.UpdatedAt, p.Now)
	}

	v := ad.LatestVersion
	if v.AdID != p.ID || v.Version != 1 || v.CityID != "tehran" || v.CategoryID != "electronics" || v.NeighbourhoodID != "tehran-vanak" {
		t.Errorf("unexpected LatestVersion: %+v", v)
	}
	if !v.CreatedAt.Equal(p.Now) {
		t.Errorf("LatestVersion.CreatedAt = %v, want %v", v.CreatedAt, p.Now)
	}
}

func TestNewAd_FullValidWithUnicodeBounds(t *testing.T) {
	p := validParams()
	// 2000 multi-byte runes (> 2000 bytes) must be accepted.
	p.Description = strings.Repeat("ش", domain.MaxDescriptionRunes)
	p.PhotoURLs = make([]string, domain.MaxPhotoURLs)
	for i := range p.PhotoURLs {
		p.PhotoURLs[i] = "https://cdn.example.com/" + strings.Repeat("a", domain.MaxPhotoURLRunes-24)
	}
	p.Criteria.TargetCategoryIDs = make([]string, domain.MaxTargetCategories)
	for i := range p.Criteria.TargetCategoryIDs {
		p.Criteria.TargetCategoryIDs[i] = fmt.Sprintf("cat-%d", i)
	}
	p.Criteria.TargetNeighbourhoodIDs = make([]string, domain.MaxTargetNeighbourhoods)
	for i := range p.Criteria.TargetNeighbourhoodIDs {
		p.Criteria.TargetNeighbourhoodIDs[i] = fmt.Sprintf("nb-%d", i)
	}

	for _, dist := range []int32{2, 5, 10} {
		d := dist
		p.Criteria.MaxDistanceKm = &d
		ad, err := domain.NewAd(p)
		if err != nil {
			t.Fatalf("NewAd(max_distance_km=%d) unexpected error: %v", dist, err)
		}
		if ad.LatestVersion.Criteria.MaxDistanceKm == nil || *ad.LatestVersion.Criteria.MaxDistanceKm != dist {
			t.Fatalf("MaxDistanceKm = %v, want %d", ad.LatestVersion.Criteria.MaxDistanceKm, dist)
		}
	}
}

func TestNewAd_RequiredFields(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(*domain.NewAdParams)
		wantCode domain.ViolationCode
	}{
		{
			name:     "nil id",
			mutate:   func(p *domain.NewAdParams) { p.ID = uuid.Nil },
			wantCode: domain.ViolationAdIDRequired,
		},
		{
			name:     "empty owner_id",
			mutate:   func(p *domain.NewAdParams) { p.OwnerID = "   " },
			wantCode: domain.ViolationOwnerIDRequired,
		},
		{
			name:     "empty category_id",
			mutate:   func(p *domain.NewAdParams) { p.CategoryID = "" },
			wantCode: domain.ViolationCategoryIDRequired,
		},
		{
			name:     "empty neighbourhood_id",
			mutate:   func(p *domain.NewAdParams) { p.NeighbourhoodID = " " },
			wantCode: domain.ViolationNeighbourhoodIDRequired,
		},
		{
			name:     "empty city_id",
			mutate:   func(p *domain.NewAdParams) { p.CityID = "" },
			wantCode: domain.ViolationCityIDRequired,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := validParams()
			tc.mutate(&p)
			_, err := domain.NewAd(p)
			assertHasViolation(t, err, tc.wantCode, -1)
		})
	}
}

func TestNewAd_DescriptionRuneLimit(t *testing.T) {
	p := validParams()
	p.Description = strings.Repeat("ی", domain.MaxDescriptionRunes+1)
	_, err := domain.NewAd(p)
	assertHasViolation(t, err, domain.ViolationDescriptionTooLong, -1)
}

func TestNewAd_PhotoURLBounds(t *testing.T) {
	t.Run("too many photos", func(t *testing.T) {
		p := validParams()
		p.PhotoURLs = make([]string, domain.MaxPhotoURLs+1)
		for i := range p.PhotoURLs {
			p.PhotoURLs[i] = fmt.Sprintf("https://cdn.example.com/%d.jpg", i)
		}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationTooManyPhotos, -1)
	})

	t.Run("empty photo url item", func(t *testing.T) {
		p := validParams()
		p.PhotoURLs = []string{"https://cdn.example.com/1.jpg", "   "}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationPhotoEmpty, 1)
	})

	t.Run("photo url exceeds rune limit", func(t *testing.T) {
		p := validParams()
		p.PhotoURLs = []string{strings.Repeat("آ", domain.MaxPhotoURLRunes+1)}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationPhotoTooLong, 0)
	})
}

func TestNewAd_CriteriaBounds(t *testing.T) {
	t.Run("too many target categories", func(t *testing.T) {
		p := validParams()
		p.Criteria.TargetCategoryIDs = make([]string, domain.MaxTargetCategories+1)
		for i := range p.Criteria.TargetCategoryIDs {
			p.Criteria.TargetCategoryIDs[i] = fmt.Sprintf("c-%d", i)
		}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationTooManyTargetCategories, -1)
	})

	t.Run("empty target category item", func(t *testing.T) {
		p := validParams()
		p.Criteria.TargetCategoryIDs = []string{"books", ""}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationTargetCategoryEmpty, 1)
	})

	t.Run("too many target neighbourhoods", func(t *testing.T) {
		p := validParams()
		p.Criteria.TargetNeighbourhoodIDs = make([]string, domain.MaxTargetNeighbourhoods+1)
		for i := range p.Criteria.TargetNeighbourhoodIDs {
			p.Criteria.TargetNeighbourhoodIDs[i] = fmt.Sprintf("n-%d", i)
		}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationTooManyTargetNeighbourhoods, -1)
	})

	t.Run("empty target neighbourhood item", func(t *testing.T) {
		p := validParams()
		p.Criteria.TargetNeighbourhoodIDs = []string{" "}
		_, err := domain.NewAd(p)
		assertHasViolation(t, err, domain.ViolationTargetNeighbourhoodEmpty, 0)
	})

	for _, invalid := range []int32{-1, 0, 1, 3, 7, 15} {
		t.Run(fmt.Sprintf("invalid max_distance_km %d", invalid), func(t *testing.T) {
			p := validParams()
			d := invalid
			p.Criteria.MaxDistanceKm = &d
			_, err := domain.NewAd(p)
			assertHasViolation(t, err, domain.ViolationInvalidMaxDistance, -1)
		})
	}
}
