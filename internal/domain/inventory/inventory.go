// Package inventory is the domain core: vehicles in a dealership's stock,
// the rule that flags aging stock, and the actions managers log on it.
// It depends on no adapter; storage is reached through the Repository port.
package inventory

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Domain errors. Adapters translate them to transport-specific responses.
var (
	// ErrNotFound means the dealership or vehicle does not exist, or the
	// vehicle belongs to a different dealership.
	ErrNotFound = errors.New("not found")
	// ErrNotAging means an action was logged on a vehicle that is not aging.
	ErrNotAging = errors.New("vehicle is not aging")
	// ErrUnavailable means the storage backend could not be reached in time.
	ErrUnavailable = errors.New("storage unavailable")
)

// ValidationError reports invalid input, keyed by field name.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	names := make([]string, 0, len(e.Fields))
	for name := range e.Fields {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s: %s", name, e.Fields[name])
	}
	return "invalid input: " + strings.Join(parts, "; ")
}

// ActionType is the kind of status or planned action logged on a vehicle.
type ActionType string

// The supported action types.
const (
	PriceReductionPlanned ActionType = "PRICE_REDUCTION_PLANNED"
	TransferToAnotherLot  ActionType = "TRANSFER_TO_ANOTHER_LOT"
	SendToAuction         ActionType = "SEND_TO_AUCTION"
	MarketingPromotion    ActionType = "MARKETING_PROMOTION"
	Hold                  ActionType = "HOLD"
	Other                 ActionType = "OTHER"
)

// Valid reports whether t is one of the supported action types.
func (t ActionType) Valid() bool {
	switch t {
	case PriceReductionPlanned, TransferToAnotherLot, SendToAuction, MarketingPromotion, Hold, Other:
		return true
	}
	return false
}

// Action is a status or planned action logged on a vehicle.
// Actions are only ever added; the newest one is the vehicle's current status.
type Action struct {
	ID        string
	VehicleID string
	Type      ActionType
	Note      string
	CreatedBy string
	CreatedAt time.Time
}

// Vehicle is a vehicle in a dealership's stock.
type Vehicle struct {
	ID           string
	DealershipID string
	VIN          string
	Make         string
	Model        string
	Year         int
	StockedOn    time.Time // a date, at midnight UTC

	// LatestAction is the most recent action, or nil if none was logged.
	LatestAction *Action

	// AgeDays and IsAging are derived from StockedOn when the vehicle is read.
	AgeDays int
	IsAging bool
}
