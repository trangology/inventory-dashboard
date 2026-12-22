// Package httpapi is the driving adapter: it exposes the inventory use cases
// as a JSON REST API under /api/v1, plus health endpoints.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/trangology/inventory-dashboard/internal/domain/inventory"
)

// Timeouts for work done inside a request.
const (
	apiTimeout   = 3 * time.Second
	readyTimeout = 1 * time.Second
)

// NewHandler returns the HTTP handler for the service. ready reports whether
// the storage backend can be reached; /readyz uses it.
func NewHandler(svc *inventory.Service, ready func(context.Context) error, logger *slog.Logger) http.Handler {
	h := &handlers{svc: svc, ready: ready, logger: logger}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.Handle("GET /api/v1/dealerships/{dealership_id}/vehicles",
		withTimeout(apiTimeout, http.HandlerFunc(h.listVehicles)))
	mux.Handle("POST /api/v1/dealerships/{dealership_id}/vehicles/{vehicle_id}/actions",
		withTimeout(apiTimeout, http.HandlerFunc(h.logAction)))

	return withRequestID(withAccessLog(logger, withRecover(logger, mux)))
}
