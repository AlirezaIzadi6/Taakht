package infrastructure

import (
	"time"

	"github.com/google/uuid"
)

// SystemClock implements application.Clock using the system UTC clock.
type SystemClock struct{}

// Now returns the current UTC time.
func (SystemClock) Now() time.Time { return time.Now().UTC() }

// UUIDGenerator implements application.IDGenerator using random v4 UUIDs.
type UUIDGenerator struct{}

// NewID generates a new UUID.
func (UUIDGenerator) NewID() uuid.UUID { return uuid.New() }
