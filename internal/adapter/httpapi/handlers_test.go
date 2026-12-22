package httpapi_test

// These tests check the HTTP contract (status codes, JSON shapes, error
// bodies, request IDs) with an in-memory repository. api_test.go checks the
// same routes end to end against PostgreSQL.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/trangology/inventory-dashboard/internal/adapter/httpapi"
	"github.com/trangology/inventory-dashboard/internal/domain/inventory"
)

var fixedNow = time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)

// stubRepo serves one dealership with one aging and one fresh vehicle, and
// returns err from every call when it is set.
type stubRepo struct{ err error }

func (s stubRepo) vehicles() []inventory.Vehicle {
	return []inventory.Vehicle{
		{ID: "aging", DealershipID: "d1", VIN: "VIN1", Make: "Toyota", Model: "Camry", Year: 2023, StockedOn: inventory.Date(fixedNow).AddDate(0, 0, -120)},
		{ID: "fresh", DealershipID: "d1", VIN: "VIN2", Make: "Honda", Model: "Civic", Year: 2024, StockedOn: inventory.Date(fixedNow).AddDate(0, 0, -30)},
	}
}

func (s stubRepo) DealershipExists(_ context.Context, id string) (bool, error) {
	return id == "d1", s.err
}

func (s stubRepo) ListVehicles(_ context.Context, q inventory.VehicleQuery) ([]inventory.Vehicle, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []inventory.Vehicle
	for _, v := range s.vehicles() {
		if q.Make == "" || strings.EqualFold(q.Make, v.Make) {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s stubRepo) CountStockedOnOrBefore(context.Context, string, time.Time) (int, error) {
	return 1, s.err
}

func (s stubRepo) Vehicle(_ context.Context, dealershipID, vehicleID string) (inventory.Vehicle, error) {
	if s.err != nil {
		return inventory.Vehicle{}, s.err
	}
	for _, v := range s.vehicles() {
		if v.ID == vehicleID && v.DealershipID == dealershipID {
			return v, nil
		}
	}
	return inventory.Vehicle{}, inventory.ErrNotFound
}

func (s stubRepo) InsertAction(_ context.Context, a inventory.Action) (inventory.Action, error) {
	a.ID, a.CreatedAt = "a1", fixedNow
	return a, s.err
}

func newServer(t *testing.T, repo inventory.Repository, ready func(context.Context) error) (*httptest.Server, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	svc := inventory.NewService(repo, func() time.Time { return fixedNow })
	if ready == nil {
		ready = func(context.Context) error { return nil }
	}
	srv := httptest.NewServer(httpapi.NewHandler(svc, ready, logger))
	t.Cleanup(srv.Close)
	return srv, logs
}

type errorBody struct {
	Error struct {
		Code   string            `json:"code"`
		Fields map[string]string `json:"fields"`
	} `json:"error"`
}

func do(t *testing.T, method, url, body string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, b
}

func TestErrorResponses(t *testing.T) {
	const list = "/api/v1/dealerships/d1/vehicles"
	const save = "/api/v1/dealerships/d1/vehicles/%s/actions"
	valid := `{"action_type":"HOLD","created_by":"lan"}`
	tests := []struct {
		name       string
		repoErr    error
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
		wantField  string
	}{
		{name: "unknown dealership", method: "GET", path: "/api/v1/dealerships/zz/vehicles", wantStatus: 404, wantCode: "NOT_FOUND"},
		{name: "min age not a number", method: "GET", path: list + "?min_age_days=abc", wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "min_age_days"},
		{name: "aging not a bool", method: "GET", path: list + "?aging=maybe", wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "aging"},
		{name: "min above max", method: "GET", path: list + "?min_age_days=9&max_age_days=3", wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "max_age_days"},
		{name: "storage unavailable on list", repoErr: inventory.ErrUnavailable, method: "GET", path: list, wantStatus: 503, wantCode: "SERVICE_UNAVAILABLE"},
		{name: "storage timeout on list", repoErr: context.DeadlineExceeded, method: "GET", path: list, wantStatus: 503, wantCode: "SERVICE_UNAVAILABLE"},
		{name: "unexpected storage error", repoErr: errors.New("boom"), method: "GET", path: list, wantStatus: 500, wantCode: "INTERNAL"},
		{name: "vehicle not aging", method: "POST", path: fmt.Sprintf(save, "fresh"), body: valid, wantStatus: 422, wantCode: "VEHICLE_NOT_AGING"},
		{name: "unknown vehicle", method: "POST", path: fmt.Sprintf(save, "nope"), body: valid, wantStatus: 404, wantCode: "NOT_FOUND"},
		{name: "unknown action type", method: "POST", path: fmt.Sprintf(save, "aging"), body: `{"action_type":"DISCOUNT","created_by":"lan"}`, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "action_type"},
		{name: "missing author", method: "POST", path: fmt.Sprintf(save, "aging"), body: `{"action_type":"HOLD"}`, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "created_by"},
		{name: "unknown field", method: "POST", path: fmt.Sprintf(save, "aging"), body: `{"action_type":"HOLD","created_by":"lan","price":1}`, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "body"},
		{name: "malformed JSON", method: "POST", path: fmt.Sprintf(save, "aging"), body: `{"action_type":`, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "body"},
		{name: "empty body", method: "POST", path: fmt.Sprintf(save, "aging"), body: ``, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "body"},
		{name: "wrong type", method: "POST", path: fmt.Sprintf(save, "aging"), body: `{"action_type":1,"created_by":"lan"}`, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "body"},
		{name: "two objects", method: "POST", path: fmt.Sprintf(save, "aging"), body: valid + valid, wantStatus: 400, wantCode: "INVALID_REQUEST", wantField: "body"},
		{name: "storage unavailable on save", repoErr: inventory.ErrUnavailable, method: "POST", path: fmt.Sprintf(save, "aging"), body: valid, wantStatus: 503, wantCode: "SERVICE_UNAVAILABLE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newServer(t, stubRepo{err: tt.repoErr}, nil)
			resp, b := do(t, tt.method, srv.URL+tt.path, tt.body, nil)
			if resp.StatusCode != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", resp.StatusCode, tt.wantStatus, b)
			}
			var got errorBody
			if err := json.Unmarshal(b, &got); err != nil {
				t.Fatalf("body is not an error object: %s", b)
			}
			if got.Error.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", got.Error.Code, tt.wantCode)
			}
			if tt.wantField != "" && got.Error.Fields[tt.wantField] == "" {
				t.Errorf("fields = %v, want an error for %q", got.Error.Fields, tt.wantField)
			}
		})
	}
}

func TestListEncodesEmptyResultAsArray(t *testing.T) {
	srv, _ := newServer(t, stubRepo{}, nil)
	resp, b := do(t, "GET", srv.URL+"/api/v1/dealerships/d1/vehicles?make=Tesla", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if !bytes.Contains(b, []byte(`"items":[]`)) || !bytes.Contains(b, []byte(`"aging_count":1`)) {
		t.Errorf("body = %s, want items [] and aging_count 1", b)
	}
}

func TestListShape(t *testing.T) {
	srv, _ := newServer(t, stubRepo{}, nil)
	resp, b := do(t, "GET", srv.URL+"/api/v1/dealerships/d1/vehicles", "", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("status = %d, content type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	var got struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	first := got.Items[0]
	for _, key := range []string{"id", "vin", "make", "model", "year", "stocked_on", "age_days", "is_aging", "latest_action"} {
		if _, ok := first[key]; !ok {
			t.Errorf("vehicle is missing %q: %v", key, first)
		}
	}
	if first["stocked_on"] != "2026-08-20" || first["age_days"] != float64(120) || first["is_aging"] != true {
		t.Errorf("vehicle = %v, want stocked_on 2026-08-20, age_days 120, is_aging true", first)
	}
}

func TestLogActionCreated(t *testing.T) {
	srv, _ := newServer(t, stubRepo{}, nil)
	resp, b := do(t, "POST", srv.URL+"/api/v1/dealerships/d1/vehicles/aging/actions",
		`{"action_type":"PRICE_REDUCTION_PLANNED","note":"cut 5%","created_by":"lan"}`, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("status = %d, want 201; body %s", resp.StatusCode, b)
	}
	want := `{"id":"a1","action_type":"PRICE_REDUCTION_PLANNED","note":"cut 5%","created_by":"lan","created_at":"2026-12-18T09:00:00Z"}`
	if strings.TrimSpace(string(b)) != want {
		t.Errorf("body = %s, want %s", b, want)
	}
}

func TestRequestIDAndAccessLog(t *testing.T) {
	srv, logs := newServer(t, stubRepo{}, nil)

	resp, _ := do(t, "GET", srv.URL+"/api/v1/dealerships/d1/vehicles", "", http.Header{"X-Request-Id": {"client-id-42"}})
	if got := resp.Header.Get("X-Request-Id"); got != "client-id-42" {
		t.Errorf("echoed X-Request-Id = %q, want client-id-42", got)
	}

	for _, sent := range []string{"", "has space", strings.Repeat("x", 129)} {
		resp, _ := do(t, "GET", srv.URL+"/healthz", "", http.Header{"X-Request-Id": {sent}})
		if got := resp.Header.Get("X-Request-Id"); len(got) != 32 {
			t.Errorf("sent %q: X-Request-Id = %q, want a generated 32-character ID", sent, got)
		}
	}

	var line map[string]any
	if err := json.Unmarshal(bytes.SplitN(logs.Bytes(), []byte("\n"), 2)[0], &line); err != nil {
		t.Fatalf("first log line is not JSON: %s", logs)
	}
	if line["request_id"] != "client-id-42" || line["route"] != "GET /api/v1/dealerships/{dealership_id}/vehicles" || line["status"] != float64(200) {
		t.Errorf("access log = %v, want request_id, route pattern and status", line)
	}
}

func TestHealthEndpoints(t *testing.T) {
	down := func(context.Context) error { return errors.New("connection refused") }
	tests := []struct {
		name       string
		ready      func(context.Context) error
		path       string
		wantStatus int
	}{
		{"healthz ignores the database", down, "/healthz", 200},
		{"readyz when the database answers", nil, "/readyz", 200},
		{"readyz when the database is down", down, "/readyz", 503},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newServer(t, stubRepo{}, tt.ready)
			resp, b := do(t, "GET", srv.URL+tt.path, "", nil)
			if resp.StatusCode != tt.wantStatus {
				t.Errorf("status = %d, want %d; body %s", resp.StatusCode, tt.wantStatus, b)
			}
		})
	}
}
