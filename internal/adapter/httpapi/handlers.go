package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/trangology/inventory-dashboard/internal/domain/inventory"
)

const maxBodyBytes = 64 << 10

type handlers struct {
	svc    *inventory.Service
	ready  func(context.Context) error
	logger *slog.Logger
}

type statusJSON struct {
	Status string `json:"status"`
}

func (h *handlers) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusJSON{Status: "ok"})
}

func (h *handlers) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
	defer cancel()
	if err := h.ready(ctx); err != nil {
		h.writeError(w, r, fmt.Errorf("%w: %v", inventory.ErrUnavailable, err))
		return
	}
	writeJSON(w, http.StatusOK, statusJSON{Status: "ok"})
}

type vehicleListJSON struct {
	Items      []vehicleJSON `json:"items"`
	AgingCount int           `json:"aging_count"`
}

type vehicleJSON struct {
	ID           string      `json:"id"`
	VIN          string      `json:"vin"`
	Make         string      `json:"make"`
	Model        string      `json:"model"`
	Year         int         `json:"year"`
	StockedOn    string      `json:"stocked_on"`
	AgeDays      int         `json:"age_days"`
	IsAging      bool        `json:"is_aging"`
	LatestAction *actionJSON `json:"latest_action"`
}

type actionJSON struct {
	ID         string    `json:"id"`
	ActionType string    `json:"action_type"`
	Note       string    `json:"note"`
	CreatedBy  string    `json:"created_by"`
	CreatedAt  time.Time `json:"created_at"`
}

func (h *handlers) listVehicles(w http.ResponseWriter, r *http.Request) {
	filter, err := parseListFilter(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	list, err := h.svc.ListVehicles(r.Context(), r.PathValue("dealership_id"), filter)
	if err != nil {
		h.writeError(w, r, err)
		return
	}

	// A non-nil slice, so an empty result encodes as [] rather than null.
	items := make([]vehicleJSON, 0, len(list.Vehicles))
	for _, v := range list.Vehicles {
		items = append(items, toVehicleJSON(v))
	}
	writeJSON(w, http.StatusOK, vehicleListJSON{Items: items, AgingCount: list.AgingCount})
}

type newActionJSON struct {
	ActionType string `json:"action_type"`
	Note       string `json:"note"`
	CreatedBy  string `json:"created_by"`
}

func (h *handlers) logAction(w http.ResponseWriter, r *http.Request) {
	var body newActionJSON
	if err := decodeJSON(w, r, &body); err != nil {
		h.writeError(w, r, err)
		return
	}
	a, err := h.svc.LogAction(r.Context(), r.PathValue("dealership_id"), r.PathValue("vehicle_id"), inventory.NewAction{
		Type:      inventory.ActionType(body.ActionType),
		Note:      body.Note,
		CreatedBy: body.CreatedBy,
	})
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, toActionJSON(a))
}

func parseListFilter(r *http.Request) (inventory.ListFilter, error) {
	q := r.URL.Query()
	f := inventory.ListFilter{Make: q.Get("make"), Model: q.Get("model")}
	fields := map[string]string{}

	for name, dst := range map[string]**int{"min_age_days": &f.MinAgeDays, "max_age_days": &f.MaxAgeDays} {
		raw := q.Get(name)
		if raw == "" {
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			fields[name] = "must be a whole number"
			continue
		}
		*dst = &n
	}
	if raw := q.Get("aging"); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err != nil {
			fields["aging"] = "must be true or false"
		}
		f.AgingOnly = b
	}

	if len(fields) > 0 {
		return f, &inventory.ValidationError{Fields: fields}
	}
	return f, nil
}

// decodeJSON reads a single JSON object from the body into dst, rejecting
// unknown fields and oversized bodies.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return &inventory.ValidationError{Fields: map[string]string{"body": bodyErrorMessage(err)}}
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return &inventory.ValidationError{Fields: map[string]string{"body": "must contain a single JSON object"}}
	}
	return nil
}

func bodyErrorMessage(err error) string {
	var maxErr *http.MaxBytesError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF):
		return "is required"
	case errors.As(err, &maxErr):
		return fmt.Sprintf("must be at most %d bytes", maxErr.Limit)
	case errors.As(err, &typeErr):
		return fmt.Sprintf("field %q must be a %s", typeErr.Field, typeErr.Type)
	default:
		// Covers syntax errors and unknown fields; the decoder's message names the problem.
		return "is not valid JSON: " + err.Error()
	}
}

func toVehicleJSON(v inventory.Vehicle) vehicleJSON {
	out := vehicleJSON{
		ID:        v.ID,
		VIN:       v.VIN,
		Make:      v.Make,
		Model:     v.Model,
		Year:      v.Year,
		StockedOn: v.StockedOn.Format(time.DateOnly),
		AgeDays:   v.AgeDays,
		IsAging:   v.IsAging,
	}
	if v.LatestAction != nil {
		a := toActionJSON(*v.LatestAction)
		out.LatestAction = &a
	}
	return out
}

func toActionJSON(a inventory.Action) actionJSON {
	return actionJSON{
		ID:         a.ID,
		ActionType: string(a.Type),
		Note:       a.Note,
		CreatedBy:  a.CreatedBy,
		CreatedAt:  a.CreatedAt.UTC(),
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// The status is already sent; an encoding error here means the client went away.
	_ = json.NewEncoder(w).Encode(v)
}
