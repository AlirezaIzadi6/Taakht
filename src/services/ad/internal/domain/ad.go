package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

const (
	MaxDescriptionRunes     = 2000
	MaxPhotoURLs            = 10
	MaxPhotoURLRunes        = 2048
	MaxTargetCategories     = 10
	MaxTargetNeighbourhoods = 30
)

// AdState represents the lifecycle state of an Ad.
type AdState string

const (
	AdStatePublished AdState = "published"
	AdStateHidden    AdState = "hidden"
	AdStateLocked    AdState = "locked"
	AdStateSuspended AdState = "suspended"
	AdStateClosed    AdState = "closed"
)

// Criteria represents the "I want" side of an Ad.
type Criteria struct {
	TargetCategoryIDs      []string
	TargetNeighbourhoodIDs []string
	MaxDistanceKm          *int32
}

// AdVersion is an immutable snapshot of an Ad at a specific version.
type AdVersion struct {
	AdID            uuid.UUID
	Version         int32
	CategoryID      string
	NeighbourhoodID string
	CityID          string
	Description     string
	PhotoURLs       []string
	Criteria        Criteria
	CreatedAt       time.Time
}

// Ad is the persistent advertisement aggregate root.
type Ad struct {
	ID             uuid.UUID
	OwnerID        string
	State          AdState
	PreviousState  *AdState
	CurrentVersion int32
	LockedBySwapID *uuid.UUID
	LatestVersion  AdVersion
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// NewAdParams carries all inputs required to construct a new Ad at version 1.
type NewAdParams struct {
	ID              uuid.UUID
	OwnerID         string
	CategoryID      string
	NeighbourhoodID string
	CityID          string
	Description     string
	PhotoURLs       []string
	Criteria        Criteria
	Now             time.Time
}

// NewAd validates domain invariants and creates a new Ad in Published state at version 1.
func NewAd(p NewAdParams) (Ad, error) {
	var violations []Violation

	if p.ID == uuid.Nil {
		violations = append(violations, Violation{Code: ViolationAdIDRequired, Index: -1, Message: "must be a non-nil UUID"})
	}
	if strings.TrimSpace(p.OwnerID) == "" {
		violations = append(violations, Violation{Code: ViolationOwnerIDRequired, Index: -1, Message: "is required"})
	}
	if strings.TrimSpace(p.CityID) == "" {
		violations = append(violations, Violation{Code: ViolationCityIDRequired, Index: -1, Message: "is required"})
	}

	violations = append(violations, ValidateItemAndCriteria(p.CategoryID, p.NeighbourhoodID, p.Description, p.PhotoURLs, p.Criteria)...)

	if len(violations) > 0 {
		return Ad{}, NewValidationError(violations...)
	}

	now := p.Now.UTC()
	photos := slices.Clone(p.PhotoURLs)
	targetCats := slices.Clone(p.Criteria.TargetCategoryIDs)
	targetNbs := slices.Clone(p.Criteria.TargetNeighbourhoodIDs)
	var maxDist *int32
	if p.Criteria.MaxDistanceKm != nil {
		d := *p.Criteria.MaxDistanceKm
		maxDist = &d
	}

	v1 := AdVersion{
		AdID:            p.ID,
		Version:         1,
		CategoryID:      p.CategoryID,
		NeighbourhoodID: p.NeighbourhoodID,
		CityID:          p.CityID,
		Description:     p.Description,
		PhotoURLs:       photos,
		Criteria: Criteria{
			TargetCategoryIDs:      targetCats,
			TargetNeighbourhoodIDs: targetNbs,
			MaxDistanceKm:          maxDist,
		},
		CreatedAt: now,
	}

	return Ad{
		ID:             p.ID,
		OwnerID:        p.OwnerID,
		State:          AdStatePublished,
		CurrentVersion: 1,
		LatestVersion:  v1,
		CreatedAt:      now,
		UpdatedAt:      now,
	}, nil
}

// ValidateItemAndCriteria checks item and criteria field invariants without I/O.
func ValidateItemAndCriteria(categoryID, neighbourhoodID, description string, photoURLs []string, criteria Criteria) []Violation {
	var violations []Violation

	if strings.TrimSpace(categoryID) == "" {
		violations = append(violations, Violation{Code: ViolationCategoryIDRequired, Index: -1, Message: "is required"})
	}
	if strings.TrimSpace(neighbourhoodID) == "" {
		violations = append(violations, Violation{Code: ViolationNeighbourhoodIDRequired, Index: -1, Message: "is required"})
	}
	if utf8.RuneCountInString(description) > MaxDescriptionRunes {
		violations = append(violations, Violation{
			Code:    ViolationDescriptionTooLong,
			Index:   -1,
			Message: fmt.Sprintf("must not exceed %d characters", MaxDescriptionRunes),
		})
	}

	violations = append(violations, validatePhotos(photoURLs)...)
	violations = append(violations, validateCriteria(criteria)...)

	return violations
}

func validatePhotos(photoURLs []string) []Violation {
	var violations []Violation
	if len(photoURLs) > MaxPhotoURLs {
		violations = append(violations, Violation{
			Code:    ViolationTooManyPhotos,
			Index:   -1,
			Message: fmt.Sprintf("must not contain more than %d items", MaxPhotoURLs),
		})
	}
	for i, u := range photoURLs {
		if strings.TrimSpace(u) == "" {
			violations = append(violations, Violation{Code: ViolationPhotoEmpty, Index: i, Message: "must not be empty"})
		} else if utf8.RuneCountInString(u) > MaxPhotoURLRunes {
			violations = append(violations, Violation{
				Code:    ViolationPhotoTooLong,
				Index:   i,
				Message: fmt.Sprintf("must not exceed %d characters", MaxPhotoURLRunes),
			})
		}
	}
	return violations
}

func validateCriteria(criteria Criteria) []Violation {
	var violations []Violation
	if len(criteria.TargetCategoryIDs) > MaxTargetCategories {
		violations = append(violations, Violation{
			Code:    ViolationTooManyTargetCategories,
			Index:   -1,
			Message: fmt.Sprintf("must not contain more than %d items", MaxTargetCategories),
		})
	}
	for i, id := range criteria.TargetCategoryIDs {
		if strings.TrimSpace(id) == "" {
			violations = append(violations, Violation{Code: ViolationTargetCategoryEmpty, Index: i, Message: "must not be empty"})
		}
	}

	if len(criteria.TargetNeighbourhoodIDs) > MaxTargetNeighbourhoods {
		violations = append(violations, Violation{
			Code:    ViolationTooManyTargetNeighbourhoods,
			Index:   -1,
			Message: fmt.Sprintf("must not contain more than %d items", MaxTargetNeighbourhoods),
		})
	}
	for i, id := range criteria.TargetNeighbourhoodIDs {
		if strings.TrimSpace(id) == "" {
			violations = append(violations, Violation{Code: ViolationTargetNeighbourhoodEmpty, Index: i, Message: "must not be empty"})
		}
	}

	if criteria.MaxDistanceKm != nil {
		switch *criteria.MaxDistanceKm {
		case 2, 5, 10:
		default:
			violations = append(violations, Violation{
				Code:    ViolationInvalidMaxDistance,
				Index:   -1,
				Message: "must be 2, 5, or 10",
			})
		}
	}
	return violations
}
