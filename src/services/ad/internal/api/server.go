package api

import (
	"context"
	"log/slog"

	"google.golang.org/protobuf/types/known/timestamppb"

	adv1 "github.com/AlirezaIzadi6/Taakht/gen/go/taakht/ad/v1"
	"github.com/AlirezaIzadi6/Taakht/libs/goplatform/identity"
	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/application"
)

// AdService defines the application use cases exposed by the gRPC server.
type AdService interface {
	CreateAd(ctx context.Context, ownerID string, in application.CreateAdInput) (application.AdDTO, error)
	GetAd(ctx context.Context, adID string) (application.AdDTO, error)
	GetAdVersion(ctx context.Context, adID string, version int32) (application.AdVersionDTO, error)
	ListMyAds(ctx context.Context, ownerID string) ([]application.AdSummary, error)
}

// Server implements taakht.ad.v1.AdServiceServer for Slice 1 RPCs.
type Server struct {
	adv1.UnimplementedAdServiceServer
	svc    AdService
	logger *slog.Logger
}

// NewServer constructs an AdServiceServer backed by svc.
func NewServer(svc AdService, logger *slog.Logger) *Server {
	return &Server{svc: svc, logger: logger}
}

// CreateAd creates an Ad at version 1 in Published state.
func (s *Server) CreateAd(ctx context.Context, req *adv1.CreateAdRequest) (*adv1.CreateAdResponse, error) {
	caller, err := identity.RequireUser(ctx)
	if err != nil {
		return nil, err
	}

	var criteria application.CriteriaDTO
	if c := req.GetCriteria(); c != nil {
		criteria = application.CriteriaDTO{
			TargetCategoryIDs:      c.GetTargetCategoryIds(),
			TargetNeighbourhoodIDs: c.GetTargetNeighbourhoodIds(),
			MaxDistanceKm:          c.MaxDistanceKm,
		}
	}

	ad, err := s.svc.CreateAd(ctx, caller.UserID, application.CreateAdInput{
		CategoryID:      req.GetCategoryId(),
		NeighbourhoodID: req.GetNeighbourhoodId(),
		Description:     req.GetDescription(),
		PhotoURLs:       req.GetPhotoUrls(),
		Criteria:        criteria,
	})
	if err != nil {
		return nil, toGRPCError(ctx, s.logger, err)
	}

	return &adv1.CreateAdResponse{
		AdId:    ad.ID.String(),
		Version: ad.CurrentVersion,
		State:   toProtoState(ad.State),
	}, nil
}

// GetAd retrieves an Ad and its latest version snapshot.
func (s *Server) GetAd(ctx context.Context, req *adv1.GetAdRequest) (*adv1.GetAdResponse, error) {
	ad, err := s.svc.GetAd(ctx, req.GetAdId())
	if err != nil {
		return nil, toGRPCError(ctx, s.logger, err)
	}

	return &adv1.GetAdResponse{
		Ad: toProtoAd(ad),
	}, nil
}

// GetAdVersion retrieves an immutable historical snapshot of an Ad.
func (s *Server) GetAdVersion(ctx context.Context, req *adv1.GetAdVersionRequest) (*adv1.GetAdVersionResponse, error) {
	v, err := s.svc.GetAdVersion(ctx, req.GetAdId(), req.GetVersion())
	if err != nil {
		return nil, toGRPCError(ctx, s.logger, err)
	}

	return &adv1.GetAdVersionResponse{
		AdVersion: toProtoAdVersion(v),
	}, nil
}

// ListMyAds returns all Ads owned by the authenticated caller.
func (s *Server) ListMyAds(ctx context.Context, _ *adv1.ListMyAdsRequest) (*adv1.ListMyAdsResponse, error) {
	caller, err := identity.RequireUser(ctx)
	if err != nil {
		return nil, err
	}

	summaries, err := s.svc.ListMyAds(ctx, caller.UserID)
	if err != nil {
		return nil, toGRPCError(ctx, s.logger, err)
	}

	ads := make([]*adv1.AdSummary, len(summaries))
	for i, item := range summaries {
		ads[i] = &adv1.AdSummary{
			Id:              item.ID.String(),
			CategoryId:      item.CategoryID,
			NeighbourhoodId: item.NeighbourhoodID,
			Description:     item.Description,
			State:           toProtoState(item.State),
			CurrentVersion:  item.CurrentVersion,
			CreatedAt:       timestamppb.New(item.CreatedAt),
			UpdatedAt:       timestamppb.New(item.UpdatedAt),
		}
	}

	return &adv1.ListMyAdsResponse{
		Ads: ads,
	}, nil
}

func toProtoAd(ad application.AdDTO) *adv1.Ad {
	return &adv1.Ad{
		Id:             ad.ID.String(),
		OwnerId:        ad.OwnerID,
		State:          toProtoState(ad.State),
		CurrentVersion: ad.CurrentVersion,
		LatestVersion:  toProtoAdVersion(ad.LatestVersion),
		CreatedAt:      timestamppb.New(ad.CreatedAt),
		UpdatedAt:      timestamppb.New(ad.UpdatedAt),
	}
}

func toProtoAdVersion(v application.AdVersionDTO) *adv1.AdVersion {
	return &adv1.AdVersion{
		AdId:            v.AdID.String(),
		Version:         v.Version,
		CategoryId:      v.CategoryID,
		NeighbourhoodId: v.NeighbourhoodID,
		CityId:          v.CityID,
		Description:     v.Description,
		PhotoUrls:       v.PhotoURLs,
		Criteria: &adv1.Criteria{
			TargetCategoryIds:      v.Criteria.TargetCategoryIDs,
			TargetNeighbourhoodIds: v.Criteria.TargetNeighbourhoodIDs,
			MaxDistanceKm:          v.Criteria.MaxDistanceKm,
		},
		CreatedAt: timestamppb.New(v.CreatedAt),
	}
}

func toProtoState(s application.AdState) adv1.AdState {
	switch s {
	case application.AdStatePublished:
		return adv1.AdState_AD_STATE_PUBLISHED
	case application.AdStateHidden:
		return adv1.AdState_AD_STATE_HIDDEN
	case application.AdStateLocked:
		return adv1.AdState_AD_STATE_LOCKED
	case application.AdStateSuspended:
		return adv1.AdState_AD_STATE_SUSPENDED
	case application.AdStateClosed:
		return adv1.AdState_AD_STATE_CLOSED
	default:
		return adv1.AdState_AD_STATE_UNSPECIFIED
	}
}
