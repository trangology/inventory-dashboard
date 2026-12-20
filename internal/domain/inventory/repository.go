package inventory

import (
	"context"
	"time"
)

// Repository is the storage port the domain needs. IDs are opaque strings;
// an ID the store cannot recognize is reported as not found.
// Implementations return ErrUnavailable when the store cannot be reached in time.
type Repository interface {
	// DealershipExists reports whether the dealership exists.
	DealershipExists(ctx context.Context, dealershipID string) (bool, error)

	// ListVehicles returns the vehicles matching q, oldest stock first
	// (ID breaks ties), each with its latest action.
	ListVehicles(ctx context.Context, q VehicleQuery) ([]Vehicle, error)

	// CountStockedOnOrBefore counts the dealership's vehicles stocked on or
	// before the given date.
	CountStockedOnOrBefore(ctx context.Context, dealershipID string, date time.Time) (int, error)

	// Vehicle returns one vehicle of the dealership, or ErrNotFound.
	Vehicle(ctx context.Context, dealershipID, vehicleID string) (Vehicle, error)

	// InsertAction stores a and returns it with its ID and CreatedAt set.
	InsertAction(ctx context.Context, a Action) (Action, error)
}

// VehicleQuery selects a dealership's vehicles. Make and Model match exactly,
// ignoring case; empty means any. Nil date bounds are unbounded; both are inclusive.
type VehicleQuery struct {
	DealershipID      string
	Make              string
	Model             string
	StockedOnOrAfter  *time.Time
	StockedOnOrBefore *time.Time
}
