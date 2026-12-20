package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/your-username/inventory-dashboard/internal/domain/inventory"
)

// Error codes returned in the error body.
const (
	codeInvalidRequest     = "INVALID_REQUEST"
	codeNotFound           = "NOT_FOUND"
	codeVehicleNotAging    = "VEHICLE_NOT_AGING"
	codeServiceUnavailable = "SERVICE_UNAVAILABLE"
	codeInternal           = "INTERNAL"
)

type errorJSON struct {
	Error errorDetailJSON `json:"error"`
}

type errorDetailJSON struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// writeError is the only place where domain errors become HTTP responses.
func (h *handlers) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var verr *inventory.ValidationError
	switch {
	case errors.As(err, &verr):
		writeJSON(w, http.StatusBadRequest, errorJSON{errorDetailJSON{
			Code: codeInvalidRequest, Message: "The request is invalid.", Fields: verr.Fields,
		}})
	case errors.Is(err, inventory.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorJSON{errorDetailJSON{
			Code: codeNotFound, Message: "The dealership or vehicle was not found.",
		}})
	case errors.Is(err, inventory.ErrNotAging):
		writeJSON(w, http.StatusUnprocessableEntity, errorJSON{errorDetailJSON{
			Code: codeVehicleNotAging, Message: "Actions can only be logged on vehicles in stock for more than 90 days.",
		}})
	case errors.Is(err, inventory.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		h.logger.WarnContext(r.Context(), "storage unavailable", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusServiceUnavailable, errorJSON{errorDetailJSON{
			Code: codeServiceUnavailable, Message: "The service is temporarily unavailable. Try again shortly.",
		}})
	default:
		h.logger.ErrorContext(r.Context(), "request failed", "request_id", requestID(r.Context()), "error", err)
		writeJSON(w, http.StatusInternalServerError, errorJSON{errorDetailJSON{
			Code: codeInternal, Message: "Something went wrong. Quote the X-Request-Id header when reporting it.",
		}})
	}
}
