package application

import (
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

// AdState represents the lifecycle state of an Ad in application outputs.
type AdState string

const (
	AdStatePublished AdState = AdState(domain.AdStatePublished)
	AdStateHidden    AdState = AdState(domain.AdStateHidden)
	AdStateLocked    AdState = AdState(domain.AdStateLocked)
	AdStateSuspended AdState = AdState(domain.AdStateSuspended)
	AdStateClosed    AdState = AdState(domain.AdStateClosed)
)

// CriteriaDTO represents the "I want" criteria in application outputs.
type CriteriaDTO struct {
	TargetCategoryIDs      []string
	TargetNeighbourhoodIDs []string
	MaxDistanceKm          *int32
}

// AdVersionDTO is the application-layer output for an immutable Ad snapshot.
type AdVersionDTO struct {
	AdID            uuid.UUID
	Version         int32
	CategoryID      string
	NeighbourhoodID string
	CityID          string
	Description     string
	PhotoURLs       []string
	Criteria        CriteriaDTO
	CreatedAt       time.Time
}

// AdDTO is the application-layer output for an Ad and its latest version.
type AdDTO struct {
	ID             uuid.UUID
	OwnerID        string
	State          AdState
	CurrentVersion int32
	LatestVersion  AdVersionDTO
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// AdSummary is a read-model projection for listing a caller's Ads.
type AdSummary struct {
	ID              uuid.UUID
	CategoryID      string
	NeighbourhoodID string
	Description     string
	State           AdState
	CurrentVersion  int32
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func toAdDTO(ad domain.Ad) AdDTO {
	return AdDTO{
		ID:             ad.ID,
		OwnerID:        ad.OwnerID,
		State:          AdState(ad.State),
		CurrentVersion: ad.CurrentVersion,
		LatestVersion:  toAdVersionDTO(ad.LatestVersion),
		CreatedAt:      ad.CreatedAt,
		UpdatedAt:      ad.UpdatedAt,
	}
}

func toAdVersionDTO(v domain.AdVersion) AdVersionDTO {
	var maxDist *int32
	if v.Criteria.MaxDistanceKm != nil {
		d := *v.Criteria.MaxDistanceKm
		maxDist = &d
	}
	return AdVersionDTO{
		AdID:            v.AdID,
		Version:         v.Version,
		CategoryID:      v.CategoryID,
		NeighbourhoodID: v.NeighbourhoodID,
		CityID:          v.CityID,
		Description:     v.Description,
		PhotoURLs:       slices.Clone(v.PhotoURLs),
		Criteria: CriteriaDTO{
			TargetCategoryIDs:      slices.Clone(v.Criteria.TargetCategoryIDs),
			TargetNeighbourhoodIDs: slices.Clone(v.Criteria.TargetNeighbourhoodIDs),
			MaxDistanceKm:          maxDist,
		},
		CreatedAt: v.CreatedAt,
	}
}
