package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

type fakeRepo struct {
	ads       map[uuid.UUID]domain.Ad
	versions  map[uuid.UUID]map[int32]domain.AdVersion
	createErr error
	created   int
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		ads:      make(map[uuid.UUID]domain.Ad),
		versions: make(map[uuid.UUID]map[int32]domain.AdVersion),
	}
}

func (r *fakeRepo) Create(_ context.Context, ad domain.Ad) error {
	r.created++
	if r.createErr != nil {
		return r.createErr
	}
	r.ads[ad.ID] = ad
	if r.versions[ad.ID] == nil {
		r.versions[ad.ID] = make(map[int32]domain.AdVersion)
	}
	r.versions[ad.ID][ad.LatestVersion.Version] = ad.LatestVersion
	return nil
}

func (r *fakeRepo) GetByID(_ context.Context, id uuid.UUID) (domain.Ad, error) {
	ad, ok := r.ads[id]
	if !ok {
		return domain.Ad{}, application.ErrAdNotFound
	}
	return ad, nil
}

func (r *fakeRepo) GetVersion(_ context.Context, adID uuid.UUID, version int32) (domain.AdVersion, error) {
	vs, ok := r.versions[adID]
	if !ok {
		return domain.AdVersion{}, application.ErrAdVersionNotFound
	}
	v, ok := vs[version]
	if !ok {
		return domain.AdVersion{}, application.ErrAdVersionNotFound
	}
	return v, nil
}

func (r *fakeRepo) ListByOwner(_ context.Context, ownerID string) ([]application.AdSummary, error) {
	var out []application.AdSummary
	for _, ad := range r.ads {
		if ad.OwnerID != ownerID {
			continue
		}
		out = append(out, application.AdSummary{
			ID:              ad.ID,
			CategoryID:      ad.LatestVersion.CategoryID,
			NeighbourhoodID: ad.LatestVersion.NeighbourhoodID,
			Description:     ad.LatestVersion.Description,
			State:           application.AdState(ad.State),
			CurrentVersion:  ad.CurrentVersion,
			CreatedAt:       ad.CreatedAt,
			UpdatedAt:       ad.UpdatedAt,
		})
	}
	for i := 0; i < len(out); i++ {
		for j := i + 1; j < len(out); j++ {
			if out[j].CreatedAt.After(out[i].CreatedAt) ||
				(out[j].CreatedAt.Equal(out[i].CreatedAt) && out[j].ID.String() > out[i].ID.String()) {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out, nil
}

type fakeTaxonomy struct {
	categories     map[string]bool
	neighbourhoods map[string]struct {
		cityID string
		active bool
	}
}

func newFakeTaxonomy() *fakeTaxonomy {
	return &fakeTaxonomy{
		categories: map[string]bool{
			"electronics": true,
			"phones":      true,
			"books":       true,
		},
		neighbourhoods: map[string]struct {
			cityID string
			active bool
		}{
			"tehran-vanak":   {cityID: "tehran", active: true},
			"tehran-tajrish": {cityID: "tehran", active: true},
			"tehran-closed":  {cityID: "tehran", active: false},
			"shiraz-eram":    {cityID: "shiraz", active: true},
		},
	}
}

func (t *fakeTaxonomy) CategoryExists(id string) bool {
	return t.categories[id]
}

func (t *fakeTaxonomy) LookupNeighbourhood(id string) (string, bool, bool) {
	n, ok := t.neighbourhoods[id]
	if !ok {
		return "", false, false
	}
	return n.cityID, n.active, true
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time { return c.now }

type fixedIDGen struct {
	id uuid.UUID
}

func (g fixedIDGen) NewID() uuid.UUID { return g.id }

func assertViolation(t *testing.T, err error, code application.ViolationCode, index int) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected validation error %q, got nil", code)
	}
	var verr *application.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("expected *application.ValidationError, got %T: %v", err, err)
	}
	for _, v := range verr.Violations {
		if v.Code == code && v.Index == index {
			return
		}
	}
	t.Fatalf("expected violation (%q, %d), got %+v", code, index, verr.Violations)
}

func TestCreateAd_Success(t *testing.T) {
	repo := newFakeRepo()
	tax := newFakeTaxonomy()
	now := time.Date(2026, 12, 23, 14, 0, 0, 0, time.UTC)
	id := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	svc := application.NewService(repo, tax, fixedClock{now: now}, fixedIDGen{id: id})

	dist := int32(5)
	ad, err := svc.CreateAd(context.Background(), " u0001 ", application.CreateAdInput{
		CategoryID:      " phones ",
		NeighbourhoodID: " tehran-vanak ",
		Description:     "گوشی سالم",
		PhotoURLs:       []string{" https://cdn.example.com/p1.jpg "},
		Criteria: application.CriteriaDTO{
			TargetCategoryIDs:      []string{" books "},
			TargetNeighbourhoodIDs: []string{" tehran-tajrish "},
			MaxDistanceKm:          &dist,
		},
	})
	if err != nil {
		t.Fatalf("CreateAd() unexpected error: %v", err)
	}
	if ad.ID != id || ad.OwnerID != "u0001" || ad.State != application.AdStatePublished || ad.CurrentVersion != 1 {
		t.Fatalf("unexpected created ad: %+v", ad)
	}
	if ad.LatestVersion.CategoryID != "phones" || ad.LatestVersion.NeighbourhoodID != "tehran-vanak" || ad.LatestVersion.PhotoURLs[0] != "https://cdn.example.com/p1.jpg" {
		t.Errorf("expected trimmed fields, got %+v", ad.LatestVersion)
	}
	if ad.LatestVersion.CityID != "tehran" {
		t.Errorf("CityID = %q, want %q", ad.LatestVersion.CityID, "tehran")
	}
	if repo.created != 1 {
		t.Errorf("repo.created = %d, want 1", repo.created)
	}
}

func TestCreateAd_Unauthenticated(t *testing.T) {
	repo := newFakeRepo()
	svc := application.NewService(repo, newFakeTaxonomy(), fixedClock{now: time.Now()}, fixedIDGen{id: uuid.New()})

	_, err := svc.CreateAd(context.Background(), "  ", application.CreateAdInput{
		CategoryID:      "electronics",
		NeighbourhoodID: "tehran-vanak",
	})
	if !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("err = %v, want ErrUnauthenticated", err)
	}
	if repo.created != 0 {
		t.Errorf("repo.created = %d, want 0", repo.created)
	}
}

func TestCreateAd_TaxonomyValidation(t *testing.T) {
	cases := []struct {
		name      string
		input     application.CreateAdInput
		wantCode  application.ViolationCode
		wantIndex int
	}{
		{
			name: "unknown category",
			input: application.CreateAdInput{
				CategoryID:      "non-existent",
				NeighbourhoodID: "tehran-vanak",
			},
			wantCode:  application.ViolationCategoryNotFound,
			wantIndex: -1,
		},
		{
			name: "unknown neighbourhood",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "unknown-nb",
			},
			wantCode:  application.ViolationNeighbourhoodNotFound,
			wantIndex: -1,
		},
		{
			name: "inactive neighbourhood",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "tehran-closed",
			},
			wantCode:  application.ViolationNeighbourhoodInactive,
			wantIndex: -1,
		},
		{
			name: "unknown target category",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "tehran-vanak",
				Criteria: application.CriteriaDTO{
					TargetCategoryIDs: []string{"books", "missing-cat"},
				},
			},
			wantCode:  application.ViolationTargetCategoryNotFound,
			wantIndex: 1,
		},
		{
			name: "unknown target neighbourhood",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "tehran-vanak",
				Criteria: application.CriteriaDTO{
					TargetNeighbourhoodIDs: []string{"missing-nb"},
				},
			},
			wantCode:  application.ViolationTargetNeighbourhoodNotFound,
			wantIndex: 0,
		},
		{
			name: "inactive target neighbourhood",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "tehran-vanak",
				Criteria: application.CriteriaDTO{
					TargetNeighbourhoodIDs: []string{"tehran-closed"},
				},
			},
			wantCode:  application.ViolationTargetNeighbourhoodInactive,
			wantIndex: 0,
		},
		{
			name: "cross-city target neighbourhood",
			input: application.CreateAdInput{
				CategoryID:      "electronics",
				NeighbourhoodID: "tehran-vanak",
				Criteria: application.CriteriaDTO{
					TargetNeighbourhoodIDs: []string{"shiraz-eram"},
				},
			},
			wantCode:  application.ViolationTargetNeighbourhoodCrossCity,
			wantIndex: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := newFakeRepo()
			svc := application.NewService(repo, newFakeTaxonomy(), fixedClock{now: time.Now()}, fixedIDGen{id: uuid.New()})

			_, err := svc.CreateAd(context.Background(), "u0001", tc.input)
			assertViolation(t, err, tc.wantCode, tc.wantIndex)
			if repo.created != 0 {
				t.Errorf("repo.created = %d, want 0", repo.created)
			}
		})
	}
}

func TestGetAd(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo.ads[id] = domain.Ad{
		ID:             id,
		OwnerID:        "u0001",
		State:          domain.AdStatePublished,
		CurrentVersion: 2,
		CreatedAt:      now,
		UpdatedAt:      now,
		LatestVersion: domain.AdVersion{
			AdID:            id,
			Version:         2,
			CategoryID:      "books",
			NeighbourhoodID: "tehran-vanak",
			CityID:          "tehran",
			CreatedAt:       now,
		},
	}
	svc := application.NewService(repo, newFakeTaxonomy(), fixedClock{now: now}, fixedIDGen{id: uuid.New()})

	ad, err := svc.GetAd(context.Background(), id.String())
	if err != nil {
		t.Fatalf("GetAd() unexpected error: %v", err)
	}
	if ad.ID != id || ad.CurrentVersion != 2 {
		t.Errorf("unexpected ad: %+v", ad)
	}

	_, err = svc.GetAd(context.Background(), "not-a-uuid")
	assertViolation(t, err, application.ViolationInvalidAdID, -1)

	_, err = svc.GetAd(context.Background(), "33333333-3333-3333-3333-333333333333")
	if !errors.Is(err, application.ErrAdNotFound) {
		t.Fatalf("expected ErrAdNotFound, got %v", err)
	}
}

func TestGetAdVersion(t *testing.T) {
	repo := newFakeRepo()
	id := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	repo.versions[id] = map[int32]domain.AdVersion{
		1: {AdID: id, Version: 1, CategoryID: "electronics", NeighbourhoodID: "tehran-vanak", CityID: "tehran", CreatedAt: now},
		2: {AdID: id, Version: 2, CategoryID: "books", NeighbourhoodID: "tehran-vanak", CityID: "tehran", CreatedAt: now},
	}
	svc := application.NewService(repo, newFakeTaxonomy(), fixedClock{now: now}, fixedIDGen{id: uuid.New()})

	v1, err := svc.GetAdVersion(context.Background(), id.String(), 1)
	if err != nil {
		t.Fatalf("GetAdVersion() unexpected error: %v", err)
	}
	if v1.Version != 1 || v1.CategoryID != "electronics" {
		t.Errorf("unexpected version: %+v", v1)
	}

	_, err = svc.GetAdVersion(context.Background(), "bad-uuid", 1)
	assertViolation(t, err, application.ViolationInvalidAdID, -1)

	_, err = svc.GetAdVersion(context.Background(), id.String(), 0)
	assertViolation(t, err, application.ViolationInvalidVersion, -1)

	_, err = svc.GetAdVersion(context.Background(), id.String(), 99)
	if !errors.Is(err, application.ErrAdVersionNotFound) {
		t.Fatalf("expected ErrAdVersionNotFound, got %v", err)
	}
}

func TestListMyAds(t *testing.T) {
	repo := newFakeRepo()
	t1 := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 23, 11, 0, 0, 0, time.UTC)
	id1 := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	id2 := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	idOther := uuid.MustParse("33333333-3333-3333-3333-333333333333")

	repo.ads[id1] = domain.Ad{ID: id1, OwnerID: "u0001", State: domain.AdStatePublished, CurrentVersion: 1, CreatedAt: t1, UpdatedAt: t1}
	repo.ads[id2] = domain.Ad{ID: id2, OwnerID: "u0001", State: domain.AdStatePublished, CurrentVersion: 1, CreatedAt: t2, UpdatedAt: t2}
	repo.ads[idOther] = domain.Ad{ID: idOther, OwnerID: "u0002", State: domain.AdStatePublished, CurrentVersion: 1, CreatedAt: t2, UpdatedAt: t2}

	svc := application.NewService(repo, newFakeTaxonomy(), fixedClock{now: t2}, fixedIDGen{id: uuid.New()})

	// Unauthenticated
	_, err := svc.ListMyAds(context.Background(), "")
	if !errors.Is(err, application.ErrUnauthenticated) {
		t.Fatalf("err = %v, want ErrUnauthenticated", err)
	}

	// Authenticated with ads
	list, err := svc.ListMyAds(context.Background(), "u0001")
	if err != nil {
		t.Fatalf("ListMyAds() unexpected error: %v", err)
	}
	if len(list) != 2 || list[0].ID != id2 || list[1].ID != id1 {
		t.Fatalf("unexpected list: %+v", list)
	}

	// Authenticated with no ads
	empty, err := svc.ListMyAds(context.Background(), "u9999")
	if err != nil {
		t.Fatalf("ListMyAds(empty) unexpected error: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("expected empty list, got %+v", empty)
	}
}
