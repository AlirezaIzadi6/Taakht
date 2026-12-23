package domain

import (
	"fmt"
	"strings"
)

// ViolationCode identifies a pure domain invariant failure without transport or external-lookup concerns.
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
)

// Violation describes a single domain invariant failure.
type Violation struct {
	Code    ViolationCode
	Index   int // -1 when not applicable to a collection element
	Message string
}

// ValidationError aggregates one or more domain invariant failures.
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
