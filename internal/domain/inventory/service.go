package inventory

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Input limits.
const (
	MaxNoteLength      = 500
	MaxCreatedByLength = 100
	maxFilterLength    = 100
)

// Service implements the inventory use cases.
type Service struct {
	repo Repository
	now  func() time.Time
}

// NewService returns a Service that stores data in repo and reads the
// current time from now, which tests replace with a fixed clock.
func NewService(repo Repository, now func() time.Time) *Service {
	return &Service{repo: repo, now: now}
}

// ListFilter narrows a vehicle list. Zero values mean no filter.
// Age bounds are in days and inclusive.
type ListFilter struct {
	Make       string
	Model      string
	MinAgeDays *int
	MaxAgeDays *int
	AgingOnly  bool
}

// VehicleList is a filtered list of vehicles with the dealership's aging count.
type VehicleList struct {
	Vehicles []Vehicle
	// AgingCount counts all of the dealership's aging vehicles, ignoring the filter.
	AgingCount int
}

// ListVehicles returns the dealership's vehicles matching f, oldest first,
// each with its age and aging flag, plus the dealership's aging count.
func (s *Service) ListVehicles(ctx context.Context, dealershipID string, f ListFilter) (VehicleList, error) {
	if err := f.validate(); err != nil {
		return VehicleList{}, err
	}
	if err := s.requireDealership(ctx, dealershipID); err != nil {
		return VehicleList{}, err
	}

	today := Date(s.now())
	earliest, latest := stockedOnRange(today, f.MinAgeDays, f.MaxAgeDays, f.AgingOnly)
	vehicles, err := s.repo.ListVehicles(ctx, VehicleQuery{
		DealershipID:      dealershipID,
		Make:              strings.TrimSpace(f.Make),
		Model:             strings.TrimSpace(f.Model),
		StockedOnOrAfter:  earliest,
		StockedOnOrBefore: latest,
	})
	if err != nil {
		return VehicleList{}, fmt.Errorf("list vehicles: %w", err)
	}
	for i := range vehicles {
		vehicles[i].AgeDays = AgeDays(vehicles[i].StockedOn, today)
		vehicles[i].IsAging = IsAging(vehicles[i].AgeDays)
	}

	agingCount, err := s.repo.CountStockedOnOrBefore(ctx, dealershipID, AgingCutoff(today))
	if err != nil {
		return VehicleList{}, fmt.Errorf("count aging vehicles: %w", err)
	}
	return VehicleList{Vehicles: vehicles, AgingCount: agingCount}, nil
}

// NewAction is the input for logging an action.
type NewAction struct {
	Type      ActionType
	Note      string
	CreatedBy string
}

// LogAction records an action on one of the dealership's vehicles.
// It returns ErrNotAging if the vehicle is not aging today.
func (s *Service) LogAction(ctx context.Context, dealershipID, vehicleID string, in NewAction) (Action, error) {
	in.Note = strings.TrimSpace(in.Note)
	in.CreatedBy = strings.TrimSpace(in.CreatedBy)
	if err := in.validate(); err != nil {
		return Action{}, err
	}

	v, err := s.repo.Vehicle(ctx, dealershipID, vehicleID)
	if err != nil {
		return Action{}, fmt.Errorf("find vehicle: %w", err)
	}
	if !IsAging(AgeDays(v.StockedOn, s.now())) {
		return Action{}, ErrNotAging
	}

	a, err := s.repo.InsertAction(ctx, Action{
		VehicleID: v.ID,
		Type:      in.Type,
		Note:      in.Note,
		CreatedBy: in.CreatedBy,
	})
	if err != nil {
		return Action{}, fmt.Errorf("insert action: %w", err)
	}
	return a, nil
}

func (s *Service) requireDealership(ctx context.Context, dealershipID string) error {
	ok, err := s.repo.DealershipExists(ctx, dealershipID)
	if err != nil {
		return fmt.Errorf("find dealership: %w", err)
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (f ListFilter) validate() error {
	fields := map[string]string{}
	if utf8.RuneCountInString(f.Make) > maxFilterLength {
		fields["make"] = fmt.Sprintf("must be at most %d characters", maxFilterLength)
	}
	if utf8.RuneCountInString(f.Model) > maxFilterLength {
		fields["model"] = fmt.Sprintf("must be at most %d characters", maxFilterLength)
	}
	if f.MinAgeDays != nil && *f.MinAgeDays < 0 {
		fields["min_age_days"] = "must be 0 or more"
	}
	if f.MaxAgeDays != nil && *f.MaxAgeDays < 0 {
		fields["max_age_days"] = "must be 0 or more"
	}
	if f.MinAgeDays != nil && f.MaxAgeDays != nil && *f.MinAgeDays > *f.MaxAgeDays {
		fields["max_age_days"] = "must not be less than min_age_days"
	}
	return fieldsError(fields)
}

func (in NewAction) validate() error {
	fields := map[string]string{}
	if !in.Type.Valid() {
		fields["action_type"] = "must be one of PRICE_REDUCTION_PLANNED, TRANSFER_TO_ANOTHER_LOT, SEND_TO_AUCTION, MARKETING_PROMOTION, HOLD, OTHER"
	}
	if utf8.RuneCountInString(in.Note) > MaxNoteLength {
		fields["note"] = fmt.Sprintf("must be at most %d characters", MaxNoteLength)
	}
	switch n := utf8.RuneCountInString(in.CreatedBy); {
	case n == 0:
		fields["created_by"] = "is required"
	case n > MaxCreatedByLength:
		fields["created_by"] = fmt.Sprintf("must be at most %d characters", MaxCreatedByLength)
	}
	return fieldsError(fields)
}

func fieldsError(fields map[string]string) error {
	if len(fields) == 0 {
		return nil
	}
	return &ValidationError{Fields: fields}
}
