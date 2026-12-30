package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

// CreateAdInput holds the inputs for creating an Ad.
type CreateAdInput struct {
	CategoryID      string
	NeighbourhoodID string
	Description     string
	PhotoURLs       []string
	Criteria        CriteriaDTO
}

// Service implements the Ad Slice 1 application use cases.
type Service struct {
	repo     AdRepository
	taxonomy TaxonomyCatalog
	clock    Clock
	idGen    IDGenerator
}

// NewService constructs a Service with its required ports.
func NewService(repo AdRepository, taxonomy TaxonomyCatalog, clock Clock, idGen IDGenerator) *Service {
	return &Service{
		repo:     repo,
		taxonomy: taxonomy,
		clock:    clock,
		idGen:    idGen,
	}
}

// CreateAd validates item/criteria and taxonomy rules, and persists the Ad at v1.
func (s *Service) CreateAd(ctx context.Context, ownerID string, in CreateAdInput) (AdDTO, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return AdDTO{}, ErrUnauthenticated
	}

	categoryID := strings.TrimSpace(in.CategoryID)
	neighbourhoodID := strings.TrimSpace(in.NeighbourhoodID)
	photoURLs := trimSlice(in.PhotoURLs)
	targetCategoryIDs := trimSlice(in.Criteria.TargetCategoryIDs)
	targetNeighbourhoodIDs := trimSlice(in.Criteria.TargetNeighbourhoodIDs)

	domainCriteria := domain.Criteria{
		TargetCategoryIDs:      targetCategoryIDs,
		TargetNeighbourhoodIDs: targetNeighbourhoodIDs,
		MaxDistanceKm:          in.Criteria.MaxDistanceKm,
	}
	violations := fromDomainViolations(
		domain.ValidateItemAndCriteria(categoryID, neighbourhoodID, in.Description, photoURLs, domainCriteria),
	)

	cityID, taxViolations := s.validateTaxonomy(categoryID, neighbourhoodID, targetCategoryIDs, targetNeighbourhoodIDs)
	violations = append(violations, taxViolations...)

	if len(violations) > 0 {
		return AdDTO{}, NewValidationError(violations...)
	}

	ad, err := domain.NewAd(domain.NewAdParams{
		ID:              s.idGen.NewID(),
		OwnerID:         ownerID,
		CategoryID:      categoryID,
		NeighbourhoodID: neighbourhoodID,
		CityID:          cityID,
		Description:     in.Description,
		PhotoURLs:       photoURLs,
		Criteria:        domainCriteria,
		Now:             s.clock.Now(),
	})
	if err != nil {
		var derr *domain.ValidationError
		if errors.As(err, &derr) {
			return AdDTO{}, NewValidationError(fromDomainViolations(derr.Violations)...)
		}
		return AdDTO{}, err
	}

	if err := s.repo.Create(ctx, ad); err != nil {
		return AdDTO{}, fmt.Errorf("create ad: %w", err)
	}
	return toAdDTO(ad), nil
}

func (s *Service) validateTaxonomy(categoryID, neighbourhoodID string, targetCategoryIDs, targetNeighbourhoodIDs []string) (string, []Violation) {
	var violations []Violation

	if categoryID != "" && !s.taxonomy.CategoryExists(categoryID) {
		violations = append(violations, Violation{
			Code:    ViolationCategoryNotFound,
			Index:   -1,
			Message: "unknown category",
		})
	}

	var cityID string
	if neighbourhoodID != "" {
		cID, active, ok := s.taxonomy.LookupNeighbourhood(neighbourhoodID)
		switch {
		case !ok:
			violations = append(violations, Violation{
				Code:    ViolationNeighbourhoodNotFound,
				Index:   -1,
				Message: "unknown neighbourhood",
			})
		case !active:
			violations = append(violations, Violation{
				Code:    ViolationNeighbourhoodInactive,
				Index:   -1,
				Message: "neighbourhood is not active",
			})
		default:
			cityID = cID
		}
	}

	for i, catID := range targetCategoryIDs {
		if catID != "" && !s.taxonomy.CategoryExists(catID) {
			violations = append(violations, Violation{
				Code:    ViolationTargetCategoryNotFound,
				Index:   i,
				Message: "unknown category",
			})
		}
	}

	violations = append(violations, s.validateTargetNeighbourhoods(cityID, targetNeighbourhoodIDs)...)
	return cityID, violations
}

func (s *Service) validateTargetNeighbourhoods(cityID string, targetNeighbourhoodIDs []string) []Violation {
	var violations []Violation
	for i, nbID := range targetNeighbourhoodIDs {
		if nbID == "" {
			continue
		}
		nbCityID, active, ok := s.taxonomy.LookupNeighbourhood(nbID)
		switch {
		case !ok:
			violations = append(violations, Violation{
				Code:    ViolationTargetNeighbourhoodNotFound,
				Index:   i,
				Message: "unknown neighbourhood",
			})
		case !active:
			violations = append(violations, Violation{
				Code:    ViolationTargetNeighbourhoodInactive,
				Index:   i,
				Message: "neighbourhood is not active",
			})
		case cityID != "" && nbCityID != cityID:
			violations = append(violations, Violation{
				Code:    ViolationTargetNeighbourhoodCrossCity,
				Index:   i,
				Message: fmt.Sprintf("must belong to city %q", cityID),
			})
		}
	}
	return violations
}

// GetAd validates adID and returns the Ad with its latest version.
func (s *Service) GetAd(ctx context.Context, adID string) (AdDTO, error) {
	id, err := uuid.Parse(strings.TrimSpace(adID))
	if err != nil {
		return AdDTO{}, NewValidationError(Violation{
			Code:    ViolationInvalidAdID,
			Index:   -1,
			Message: "must be a valid UUID",
		})
	}
	ad, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return AdDTO{}, err
	}
	return toAdDTO(ad), nil
}

// GetAdVersion validates adID and version >= 1, returning the historical AdVersion snapshot.
func (s *Service) GetAdVersion(ctx context.Context, adID string, version int32) (AdVersionDTO, error) {
	var violations []Violation
	id, err := uuid.Parse(strings.TrimSpace(adID))
	if err != nil {
		violations = append(violations, Violation{
			Code:    ViolationInvalidAdID,
			Index:   -1,
			Message: "must be a valid UUID",
		})
	}
	if version < 1 {
		violations = append(violations, Violation{
			Code:    ViolationInvalidVersion,
			Index:   -1,
			Message: "must be >= 1",
		})
	}
	if len(violations) > 0 {
		return AdVersionDTO{}, NewValidationError(violations...)
	}
	v, err := s.repo.GetVersion(ctx, id, version)
	if err != nil {
		return AdVersionDTO{}, err
	}
	return toAdVersionDTO(v), nil
}

// ListMyAds returns all Ads owned by ownerID ordered newest-first.
func (s *Service) ListMyAds(ctx context.Context, ownerID string) ([]AdSummary, error) {
	ownerID = strings.TrimSpace(ownerID)
	if ownerID == "" {
		return nil, ErrUnauthenticated
	}
	return s.repo.ListByOwner(ctx, ownerID)
}

func trimSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = strings.TrimSpace(s)
	}
	return out
}
