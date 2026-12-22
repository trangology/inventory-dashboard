package inventory_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/trangology/inventory-dashboard/internal/domain/inventory"
)

var now = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

func daysAgo(n int) time.Time { return inventory.Date(now).AddDate(0, 0, -n) }

// fakeRepo is an in-memory Repository for testing the domain rules.
type fakeRepo struct {
	dealerships map[string]bool
	vehicles    []inventory.Vehicle
	inserted    []inventory.Action
	lastQuery   inventory.VehicleQuery
}

func (r *fakeRepo) DealershipExists(_ context.Context, id string) (bool, error) {
	return r.dealerships[id], nil
}

func (r *fakeRepo) ListVehicles(_ context.Context, q inventory.VehicleQuery) ([]inventory.Vehicle, error) {
	r.lastQuery = q
	var out []inventory.Vehicle
	for _, v := range r.vehicles {
		if v.DealershipID == q.DealershipID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (r *fakeRepo) CountStockedOnOrBefore(_ context.Context, dealershipID string, date time.Time) (int, error) {
	n := 0
	for _, v := range r.vehicles {
		if v.DealershipID == dealershipID && !v.StockedOn.After(date) {
			n++
		}
	}
	return n, nil
}

func (r *fakeRepo) Vehicle(_ context.Context, dealershipID, vehicleID string) (inventory.Vehicle, error) {
	for _, v := range r.vehicles {
		if v.ID == vehicleID && v.DealershipID == dealershipID {
			return v, nil
		}
	}
	return inventory.Vehicle{}, inventory.ErrNotFound
}

func (r *fakeRepo) InsertAction(_ context.Context, a inventory.Action) (inventory.Action, error) {
	a.ID = "action-1"
	a.CreatedAt = now
	r.inserted = append(r.inserted, a)
	return a, nil
}

func newFixture() (*inventory.Service, *fakeRepo) {
	repo := &fakeRepo{
		dealerships: map[string]bool{"d1": true, "d2": true},
		vehicles: []inventory.Vehicle{
			{ID: "v90", DealershipID: "d1", StockedOn: daysAgo(90)},
			{ID: "v91", DealershipID: "d1", StockedOn: daysAgo(91)},
			{ID: "v200", DealershipID: "d1", StockedOn: daysAgo(200)},
			{ID: "other", DealershipID: "d2", StockedOn: daysAgo(150)},
		},
	}
	return inventory.NewService(repo, func() time.Time { return now }), repo
}

func TestLogActionOnAgingVehicle(t *testing.T) {
	svc, repo := newFixture()

	got, err := svc.LogAction(context.Background(), "d1", "v91", inventory.NewAction{
		Type: inventory.PriceReductionPlanned, Note: "  cut 5%  ", CreatedBy: " lan ",
	})
	if err != nil {
		t.Fatalf("LogAction() error = %v", err)
	}
	if len(repo.inserted) != 1 {
		t.Fatalf("inserted %d actions, want 1", len(repo.inserted))
	}
	if got.VehicleID != "v91" || got.Type != inventory.PriceReductionPlanned || got.Note != "cut 5%" || got.CreatedBy != "lan" {
		t.Errorf("LogAction() = %+v, want trimmed note and author on v91", got)
	}
}

func TestLogActionRejectsVehicleThatIsNotAging(t *testing.T) {
	svc, repo := newFixture()

	_, err := svc.LogAction(context.Background(), "d1", "v90", inventory.NewAction{
		Type: inventory.Hold, CreatedBy: "lan",
	})
	if !errors.Is(err, inventory.ErrNotAging) {
		t.Fatalf("LogAction() error = %v, want ErrNotAging", err)
	}
	if len(repo.inserted) != 0 {
		t.Errorf("inserted %d actions, want none", len(repo.inserted))
	}
}

func TestLogActionNotFound(t *testing.T) {
	tests := []struct {
		name                    string
		dealershipID, vehicleID string
	}{
		{"unknown vehicle", "d1", "missing"},
		{"another dealership's vehicle", "d1", "other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := newFixture()
			_, err := svc.LogAction(context.Background(), tt.dealershipID, tt.vehicleID, inventory.NewAction{
				Type: inventory.Hold, CreatedBy: "lan",
			})
			if !errors.Is(err, inventory.ErrNotFound) {
				t.Fatalf("LogAction() error = %v, want ErrNotFound", err)
			}
			if len(repo.inserted) != 0 {
				t.Errorf("inserted %d actions, want none", len(repo.inserted))
			}
		})
	}
}

func TestLogActionValidation(t *testing.T) {
	// Multi-byte characters, so the limits are shown to count characters, not bytes.
	long := func(n int) string { return strings.Repeat("é", n) }
	tests := []struct {
		name      string
		in        inventory.NewAction
		wantField string
	}{
		{"unknown type", inventory.NewAction{Type: "DISCOUNT", CreatedBy: "lan"}, "action_type"},
		{"missing author", inventory.NewAction{Type: inventory.Hold, CreatedBy: "   "}, "created_by"},
		{"author too long", inventory.NewAction{Type: inventory.Hold, CreatedBy: long(101)}, "created_by"},
		{"note too long", inventory.NewAction{Type: inventory.Hold, CreatedBy: "lan", Note: long(501)}, "note"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo := newFixture()
			_, err := svc.LogAction(context.Background(), "d1", "v91", tt.in)
			var verr *inventory.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("LogAction() error = %v, want ValidationError", err)
			}
			if _, ok := verr.Fields[tt.wantField]; !ok {
				t.Errorf("fields = %v, want an error for %q", verr.Fields, tt.wantField)
			}
			if len(repo.inserted) != 0 {
				t.Errorf("inserted %d actions, want none", len(repo.inserted))
			}
		})
	}
}

func TestLogActionAcceptsLimits(t *testing.T) {
	svc, _ := newFixture()
	_, err := svc.LogAction(context.Background(), "d1", "v91", inventory.NewAction{
		Type: inventory.Other, Note: strings.Repeat("é", 500), CreatedBy: strings.Repeat("a", 100),
	})
	if err != nil {
		t.Fatalf("LogAction() with a 500-character note: error = %v", err)
	}
}

func TestListVehiclesAnnotatesAgeAndCountsAging(t *testing.T) {
	svc, _ := newFixture()

	got, err := svc.ListVehicles(context.Background(), "d1", inventory.ListFilter{})
	if err != nil {
		t.Fatalf("ListVehicles() error = %v", err)
	}
	want := map[string]struct {
		age   int
		aging bool
	}{
		"v90":  {90, false},
		"v91":  {91, true},
		"v200": {200, true},
	}
	if len(got.Vehicles) != len(want) {
		t.Fatalf("got %d vehicles, want %d", len(got.Vehicles), len(want))
	}
	for _, v := range got.Vehicles {
		w := want[v.ID]
		if v.AgeDays != w.age || v.IsAging != w.aging {
			t.Errorf("%s: age_days=%d is_aging=%v, want %d %v", v.ID, v.AgeDays, v.IsAging, w.age, w.aging)
		}
	}
	if got.AgingCount != 2 {
		t.Errorf("AgingCount = %d, want 2", got.AgingCount)
	}
}

func TestListVehiclesPassesDateBounds(t *testing.T) {
	svc, repo := newFixture()
	minAge, maxAge := 10, 100

	_, err := svc.ListVehicles(context.Background(), "d1", inventory.ListFilter{
		Make: " Toyota ", MinAgeDays: &minAge, MaxAgeDays: &maxAge,
	})
	if err != nil {
		t.Fatalf("ListVehicles() error = %v", err)
	}
	q := repo.lastQuery
	if q.Make != "Toyota" {
		t.Errorf("Make = %q, want trimmed %q", q.Make, "Toyota")
	}
	if q.StockedOnOrBefore == nil || !q.StockedOnOrBefore.Equal(daysAgo(10)) {
		t.Errorf("StockedOnOrBefore = %v, want %v", q.StockedOnOrBefore, daysAgo(10))
	}
	if q.StockedOnOrAfter == nil || !q.StockedOnOrAfter.Equal(daysAgo(100)) {
		t.Errorf("StockedOnOrAfter = %v, want %v", q.StockedOnOrAfter, daysAgo(100))
	}
}

func TestListVehiclesErrors(t *testing.T) {
	neg, five, three := -1, 5, 3
	tests := []struct {
		name         string
		dealershipID string
		filter       inventory.ListFilter
		wantNotFound bool
		wantField    string
	}{
		{name: "unknown dealership", dealershipID: "missing", wantNotFound: true},
		{name: "negative min", dealershipID: "d1", filter: inventory.ListFilter{MinAgeDays: &neg}, wantField: "min_age_days"},
		{name: "min above max", dealershipID: "d1", filter: inventory.ListFilter{MinAgeDays: &five, MaxAgeDays: &three}, wantField: "max_age_days"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, _ := newFixture()
			_, err := svc.ListVehicles(context.Background(), tt.dealershipID, tt.filter)
			if tt.wantNotFound {
				if !errors.Is(err, inventory.ErrNotFound) {
					t.Fatalf("error = %v, want ErrNotFound", err)
				}
				return
			}
			var verr *inventory.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("error = %v, want ValidationError", err)
			}
			if _, ok := verr.Fields[tt.wantField]; !ok {
				t.Errorf("fields = %v, want an error for %q", verr.Fields, tt.wantField)
			}
		})
	}
}
