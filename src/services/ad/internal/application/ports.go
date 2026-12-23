package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/AlirezaIzadi6/Taakht/src/services/ad/internal/domain"
)

// AdRepository persists and retrieves Ad aggregates and immutable versions.
type AdRepository interface {
	Create(ctx context.Context, ad domain.Ad) error
	GetByID(ctx context.Context, id uuid.UUID) (domain.Ad, error)
	GetVersion(ctx context.Context, adID uuid.UUID, version int32) (domain.AdVersion, error)
	ListByOwner(ctx context.Context, ownerID string) ([]AdSummary, error)
}

// TaxonomyCatalog provides read-only lookup for categories and active neighbourhoods.
type TaxonomyCatalog interface {
	CategoryExists(id string) bool
	LookupNeighbourhood(id string) (cityID string, active bool, ok bool)
}

// Clock provides the current time.
type Clock interface {
	Now() time.Time
}

// IDGenerator produces unique Ad identifiers.
type IDGenerator interface {
	NewID() uuid.UUID
}
