package postgres

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/your-username/inventory-dashboard/internal/domain/inventory"
)

// Repository implements inventory.Repository with PostgreSQL.
type Repository struct {
	pool *pgxpool.Pool
}

// NewRepository returns a Repository that uses pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

var _ inventory.Repository = (*Repository)(nil)

// DealershipExists reports whether the dealership exists.
func (r *Repository) DealershipExists(ctx context.Context, dealershipID string) (bool, error) {
	if !validUUID(dealershipID) {
		return false, nil
	}
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM dealerships WHERE id = $1)`, dealershipID).Scan(&exists)
	if err != nil {
		return false, storageError(err)
	}
	return exists, nil
}

// ListVehicles returns the vehicles matching q, oldest stock first, each with
// its latest action.
func (r *Repository) ListVehicles(ctx context.Context, q inventory.VehicleQuery) ([]inventory.Vehicle, error) {
	if !validUUID(q.DealershipID) {
		return nil, nil
	}

	// Conditions are added only when set, so every plan can use the
	// (dealership_id, stocked_on, id) index for the date range and the sort.
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, strings.ReplaceAll(cond, "?", "$"+strconv.Itoa(len(args))))
	}
	add("v.dealership_id = ?", q.DealershipID)
	if q.Make != "" {
		add("lower(v.make) = lower(?)", q.Make)
	}
	if q.Model != "" {
		add("lower(v.model) = lower(?)", q.Model)
	}
	if q.StockedOnOrAfter != nil {
		add("v.stocked_on >= ?", *q.StockedOnOrAfter)
	}
	if q.StockedOnOrBefore != nil {
		add("v.stocked_on <= ?", *q.StockedOnOrBefore)
	}

	sql := `
SELECT v.id::text, v.dealership_id::text, v.vin, v.make, v.model, v.year, v.stocked_on,
       a.id::text, a.action_type, a.note, a.created_by, a.created_at
FROM vehicles v
LEFT JOIN LATERAL (
    SELECT va.id, va.action_type, va.note, va.created_by, va.created_at
    FROM vehicle_actions va
    WHERE va.vehicle_id = v.id
    ORDER BY va.created_at DESC, va.id DESC
    LIMIT 1
) a ON true
WHERE ` + strings.Join(where, " AND ") + `
ORDER BY v.stocked_on, v.id`

	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()

	var vehicles []inventory.Vehicle
	for rows.Next() {
		var v inventory.Vehicle
		var actionID, actionType, note, createdBy *string
		var createdAt *time.Time
		if err := rows.Scan(&v.ID, &v.DealershipID, &v.VIN, &v.Make, &v.Model, &v.Year, &v.StockedOn,
			&actionID, &actionType, &note, &createdBy, &createdAt); err != nil {
			return nil, storageError(err)
		}
		if actionID != nil {
			v.LatestAction = &inventory.Action{
				ID:        *actionID,
				VehicleID: v.ID,
				Type:      inventory.ActionType(*actionType),
				Note:      *note,
				CreatedBy: *createdBy,
				CreatedAt: *createdAt,
			}
		}
		vehicles = append(vehicles, v)
	}
	if err := rows.Err(); err != nil {
		return nil, storageError(err)
	}
	return vehicles, nil
}

// CountStockedOnOrBefore counts the dealership's vehicles stocked on or before date.
func (r *Repository) CountStockedOnOrBefore(ctx context.Context, dealershipID string, date time.Time) (int, error) {
	if !validUUID(dealershipID) {
		return 0, nil
	}
	var n int
	err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM vehicles WHERE dealership_id = $1 AND stocked_on <= $2`,
		dealershipID, date).Scan(&n)
	if err != nil {
		return 0, storageError(err)
	}
	return n, nil
}

// Vehicle returns one of the dealership's vehicles, or inventory.ErrNotFound.
func (r *Repository) Vehicle(ctx context.Context, dealershipID, vehicleID string) (inventory.Vehicle, error) {
	if !validUUID(dealershipID) || !validUUID(vehicleID) {
		return inventory.Vehicle{}, inventory.ErrNotFound
	}
	var v inventory.Vehicle
	err := r.pool.QueryRow(ctx, `
SELECT id::text, dealership_id::text, vin, make, model, year, stocked_on
FROM vehicles
WHERE id = $1 AND dealership_id = $2`, vehicleID, dealershipID).
		Scan(&v.ID, &v.DealershipID, &v.VIN, &v.Make, &v.Model, &v.Year, &v.StockedOn)
	if errors.Is(err, pgx.ErrNoRows) {
		return inventory.Vehicle{}, inventory.ErrNotFound
	}
	if err != nil {
		return inventory.Vehicle{}, storageError(err)
	}
	return v, nil
}

// InsertAction stores a and returns it with its ID and CreatedAt set.
func (r *Repository) InsertAction(ctx context.Context, a inventory.Action) (inventory.Action, error) {
	err := r.pool.QueryRow(ctx, `
INSERT INTO vehicle_actions (vehicle_id, action_type, note, created_by)
VALUES ($1, $2, $3, $4)
RETURNING id::text, created_at`, a.VehicleID, string(a.Type), a.Note, a.CreatedBy).
		Scan(&a.ID, &a.CreatedAt)
	if err != nil {
		return inventory.Action{}, storageError(err)
	}
	return a, nil
}

// storageError marks errors that mean the database could not be reached or
// did not answer in time as inventory.ErrUnavailable, keeping the cause.
func storageError(err error) error {
	var connErr *pgconn.ConnectError
	var netErr net.Error
	var pgErr *pgconn.PgError
	switch {
	case errors.As(err, &connErr),
		errors.As(err, &netErr),
		pgconn.Timeout(err),
		errors.Is(err, context.DeadlineExceeded),
		errors.Is(err, io.EOF),
		errors.Is(err, io.ErrUnexpectedEOF),
		errors.Is(err, net.ErrClosed):
		return fmt.Errorf("%w: %w", inventory.ErrUnavailable, err)
	case errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "08") || strings.HasPrefix(pgErr.Code, "57")):
		// Class 08: connection exception. Class 57: operator intervention,
		// such as the server shutting down.
		return fmt.Errorf("%w: %w", inventory.ErrUnavailable, err)
	}
	return err
}

// validUUID reports whether s is a UUID in the canonical 8-4-4-4-12 form.
// Checking here keeps malformed IDs from reaching PostgreSQL as cast errors.
func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
				return false
			}
		}
	}
	return true
}
