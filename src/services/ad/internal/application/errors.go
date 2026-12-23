package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

var (
	// ErrAdNotFound indicates the requested Ad does not exist.
	ErrAdNotFound = errors.New("ad not found")
	// ErrAdVersionNotFound indicates the requested AdVersion does not exist.
	ErrAdVersionNotFound = errors.New("ad version not found")
	// ErrUnauthenticated indicates the caller has no authenticated identity.
	ErrUnauthenticated = errors.New("unauthenticated")
)

// ViolationCode identifies a validation failure at the application boundary.
type ViolationCode string

const (
	ViolationAdIDRequired                ViolationCode = "ad_id_required"
	ViolationOwnerIDRequired             ViolationCode = "owner_id_required"
	ViolationCategoryIDRequired          ViolationCode = "category_id_required"
	ViolationNeighbourhoodIDRequired     ViolationCode = "neighbourhood_id_required"
	ViolationCityIDRequired              ViolationCode = "city_id_required"
	ViolationDescriptionTooLong          ViolationCode = "description_too_long"
	ViolationTooManyPhotos               ViolationCode = "too_many_photos"
	ViolationPhotoEmpty                  ViolationCode = "photo_empty"
	ViolationPhotoTooLong                ViolationCode = "photo_too_long"
	ViolationTooManyTargetCategories     ViolationCode = "too_many_target_categories"
	ViolationTargetCategoryEmpty         ViolationCode = "target_category_empty"
	ViolationTooManyTargetNeighbourhoods ViolationCode = "too_many_target_neighbourhoods"
	ViolationTargetNeighbourhoodEmpty    ViolationCode = "target_neighbourhood_empty"
	ViolationInvalidMaxDistance          ViolationCode = "invalid_max_distance"

	ViolationCategoryNotFound             ViolationCode = "category_not_found"
	ViolationNeighbourhoodNotFound        ViolationCode = "neighbourhood_not_found"
	ViolationNeighbourhoodInactive        ViolationCode = "neighbourhood_inactive"
	ViolationTargetCategoryNotFound       ViolationCode = "target_category_not_found"
	ViolationTargetNeighbourhoodNotFound  ViolationCode = "target_neighbourhood_not_found"
	ViolationTargetNeighbourhoodInactive  ViolationCode = "target_neighbourhood_inactive"
	ViolationTargetNeighbourhoodCrossCity ViolationCode = "target_neighbourhood_cross_city"
	ViolationInvalidAdID                  ViolationCode = "invalid_ad_id"
	ViolationInvalidVersion               ViolationCode = "invalid_version"
)

// Violation describes a single validation failure returned by an application use case.
type Violation struct {
	Code    ViolationCode
	Index   int // -1 when not applicable to a collection element
	Message string
}

// ValidationError aggregates one or more application validation failures.
type ValidationError struct {
	Violations []Violation
}

// NewValidationError constructs a ValidationError from the provided violations.
func NewValidationError(violations ...Violation) *ValidationError {
	return &ValidationError{Violations: violations}
}

func (e *ValidationError) Error() string {
	if e == nil || len(e.Violations) == 0 {
		return "validation failed"
	}
	parts := make([]string, len(e.Violations))
	for i, v := range e.Violations {
		if v.Index >= 0 {
			parts[i] = fmt.Sprintf("%s[%d]: %s", v.Code, v.Index, v.Message)
		} else {
			parts[i] = fmt.Sprintf("%s: %s", v.Code, v.Message)
		}
	}
	return "validation failed: " + strings.Join(parts, "; ")
}

func fromDomainViolations(dv []domain.Violation) []Violation {
	if len(dv) == 0 {
		return nil
	}
	out := make([]Violation, len(dv))
	for i, v := range dv {
		out[i] = Violation{
			Code:    ViolationCode(v.Code),
			Index:   v.Index,
			Message: v.Message,
		}
	}
	return out
}
