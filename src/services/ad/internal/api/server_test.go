package api

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	adv1 "github.com/AlirezaIzadi6/Taakht/gen/go/taakht/ad/v1"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/identity"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
)

type stubAdService struct {
	createFn     func(ctx context.Context, ownerID string, in application.CreateAdInput) (application.AdDTO, error)
	getAdFn      func(ctx context.Context, adID string) (application.AdDTO, error)
	getVersionFn func(ctx context.Context, adID string, version int32) (application.AdVersionDTO, error)
	listMyAdsFn  func(ctx context.Context, ownerID string) ([]application.AdSummary, error)
}

func (s *stubAdService) CreateAd(ctx context.Context, ownerID string, in application.CreateAdInput) (application.AdDTO, error) {
	return s.createFn(ctx, ownerID, in)
}

func (s *stubAdService) GetAd(ctx context.Context, adID string) (application.AdDTO, error) {
	return s.getAdFn(ctx, adID)
}

func (s *stubAdService) GetAdVersion(ctx context.Context, adID string, version int32) (application.AdVersionDTO, error) {
	return s.getVersionFn(ctx, adID, version)
}

func (s *stubAdService) ListMyAds(ctx context.Context, ownerID string) ([]application.AdSummary, error) {
	return s.listMyAdsFn(ctx, ownerID)
}

func TestServer_RequireUserOnCreateAndList(t *testing.T) {
	srv := NewServer(&stubAdService{}, nil)

	if _, err := srv.CreateAd(context.Background(), &adv1.CreateAdRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Errorf("CreateAd unauthenticated code = %v, want Unauthenticated", status.Code(err))
	}
	if _, err := srv.ListMyAds(context.Background(), &adv1.ListMyAdsRequest{}); status.Code(err) != codes.Unauthenticated {
		t.Errorf("ListMyAds unauthenticated code = %v, want Unauthenticated", status.Code(err))
	}
}

func TestServer_CreateAdNilCriteriaAndMapping(t *testing.T) {
	id := uuid.MustParse("aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa")
	var gotOwner string
	var gotInput application.CreateAdInput

	srv := NewServer(&stubAdService{
		createFn: func(_ context.Context, ownerID string, in application.CreateAdInput) (application.AdDTO, error) {
			gotOwner = ownerID
			gotInput = in
			return application.AdDTO{
				ID:             id,
				OwnerID:        ownerID,
				State:          application.AdStatePublished,
				CurrentVersion: 1,
			}, nil
		},
	}, nil)

	ctx := identity.WithCaller(context.Background(), identity.Caller{UserID: "u0001", Role: "user"})
	resp, err := srv.CreateAd(ctx, &adv1.CreateAdRequest{
		CategoryId:      "electronics",
		NeighbourhoodId: "tehran-vanak",
		Criteria:        nil,
	})
	if err != nil {
		t.Fatalf("CreateAd() unexpected error: %v", err)
	}
	if gotOwner != "u0001" || gotInput.CategoryID != "electronics" {
		t.Errorf("unexpected input forwarded: owner=%q input=%+v", gotOwner, gotInput)
	}
	if resp.GetAdId() != id.String() || resp.GetVersion() != 1 || resp.GetState() != adv1.AdState_AD_STATE_PUBLISHED {
		t.Errorf("unexpected response: %+v", resp)
	}
}

func TestServer_GetAndListMapping(t *testing.T) {
	id := uuid.MustParse("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

	srv := NewServer(&stubAdService{
		getAdFn: func(_ context.Context, adID string) (application.AdDTO, error) {
			return application.AdDTO{
				ID:             id,
				OwnerID:        "u0001",
				State:          application.AdStatePublished,
				CurrentVersion: 1,
				CreatedAt:      now,
				UpdatedAt:      now,
				LatestVersion: application.AdVersionDTO{
					AdID:            id,
					Version:         1,
					CategoryID:      "books",
					NeighbourhoodID: "tehran-vanak",
					CityID:          "tehran",
					CreatedAt:       now,
				},
			}, nil
		},
		getVersionFn: func(_ context.Context, adID string, version int32) (application.AdVersionDTO, error) {
			return application.AdVersionDTO{
				AdID:            id,
				Version:         version,
				CategoryID:      "books",
				NeighbourhoodID: "tehran-vanak",
				CityID:          "tehran",
				CreatedAt:       now,
			}, nil
		},
		listMyAdsFn: func(_ context.Context, ownerID string) ([]application.AdSummary, error) {
			return []application.AdSummary{{
				ID:              id,
				CategoryID:      "books",
				NeighbourhoodID: "tehran-vanak",
				State:           application.AdStateHidden,
				CurrentVersion:  2,
				CreatedAt:       now,
				UpdatedAt:       now,
			}}, nil
		},
	}, nil)

	getResp, err := srv.GetAd(context.Background(), &adv1.GetAdRequest{AdId: id.String()})
	if err != nil || getResp.GetAd().GetLatestVersion().GetCityId() != "tehran" {
		t.Fatalf("GetAd() = (%+v, %v)", getResp, err)
	}

	verResp, err := srv.GetAdVersion(context.Background(), &adv1.GetAdVersionRequest{AdId: id.String(), Version: 1})
	if err != nil || verResp.GetAdVersion().GetVersion() != 1 {
		t.Fatalf("GetAdVersion() = (%+v, %v)", verResp, err)
	}

	ctx := identity.WithCaller(context.Background(), identity.Caller{UserID: "u0001"})
	listResp, err := srv.ListMyAds(ctx, &adv1.ListMyAdsRequest{})
	if err != nil || len(listResp.GetAds()) != 1 || listResp.GetAds()[0].GetState() != adv1.AdState_AD_STATE_HIDDEN {
		t.Fatalf("ListMyAds() = (%+v, %v)", listResp, err)
	}
}
