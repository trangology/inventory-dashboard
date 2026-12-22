package httpapi_test

// End-to-end tests: real HTTP handler, real PostgreSQL, fixed clock.
// They need TEST_DATABASE_URL and skip without it, except the
// database-unavailable test, which needs no database at all.
// Test names carry the acceptance criterion they cover.

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/trangology/inventory-dashboard/internal/adapter/httpapi"
	"github.com/trangology/inventory-dashboard/internal/adapter/postgres"
	"github.com/trangology/inventory-dashboard/internal/domain/inventory"
)

const (
	dealer1 = "11111111-1111-4111-8111-111111111111"
	dealer2 = "22222222-2222-4222-8222-222222222222"
	unknown = "99999999-9999-4999-8999-999999999999"
)

type vehicleList struct {
	Items []struct {
		ID           string
		VIN          string
		Make         string
		Model        string
		Year         int
		StockedOn    string `json:"stocked_on"`
		AgeDays      int    `json:"age_days"`
		IsAging      bool   `json:"is_aging"`
		LatestAction *struct {
			ID         string
			ActionType string `json:"action_type"`
			Note       string
			CreatedBy  string `json:"created_by"`
		} `json:"latest_action"`
	}
	AgingCount int `json:"aging_count"`
}

// testDB connects to TEST_DATABASE_URL, applies migrations and empties the tables.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set; skipping end-to-end test")
	}
	ctx := context.Background()
	pool, err := postgres.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE vehicle_actions, vehicles, dealerships`); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO dealerships (id, name) VALUES ($1, 'One'), ($2, 'Two')`, dealer1, dealer2); err != nil {
		t.Fatalf("insert dealerships: %v", err)
	}
	return pool
}

// addVehicle inserts a vehicle stocked ageDays before the fixed test date and returns its ID.
func addVehicle(t *testing.T, pool *pgxpool.Pool, dealershipID, vin, make, model string, ageDays int) string {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
INSERT INTO vehicles (dealership_id, vin, make, model, year, stocked_on)
VALUES ($1, $2, $3, $4, 2023, $5) RETURNING id::text`,
		dealershipID, vin, make, model, inventory.Date(fixedNow).AddDate(0, 0, -ageDays)).Scan(&id)
	if err != nil {
		t.Fatalf("insert vehicle: %v", err)
	}
	return id
}

func countActions(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM vehicle_actions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func apiServer(t *testing.T, pool *pgxpool.Pool) *httptest.Server {
	t.Helper()
	svc := inventory.NewService(postgres.NewRepository(pool), func() time.Time { return fixedNow })
	srv := httptest.NewServer(httpapi.NewHandler(svc, pool.Ping, slog.New(slog.NewTextHandler(io.Discard, nil))))
	t.Cleanup(srv.Close)
	return srv
}

func listVehicles(t *testing.T, baseURL, dealershipID, query string) vehicleList {
	t.Helper()
	resp, b := do(t, "GET", baseURL+"/api/v1/dealerships/"+dealershipID+"/vehicles"+query, "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list%s: status = %d, body %s", query, resp.StatusCode, b)
	}
	var list vehicleList
	if err := json.Unmarshal(b, &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	return list
}

func saveAction(t *testing.T, baseURL, dealershipID, vehicleID, body string) (int, []byte) {
	t.Helper()
	resp, b := do(t, "POST", baseURL+"/api/v1/dealerships/"+dealershipID+"/vehicles/"+vehicleID+"/actions", body, nil)
	return resp.StatusCode, b
}

func vins(l vehicleList) string {
	var out []string
	for _, v := range l.Items {
		out = append(out, v.VIN)
	}
	return strings.Join(out, ",")
}

func TestAC1ListIsScopedToDealershipWithAgingCount(t *testing.T) {
	pool := testDB(t)
	addVehicle(t, pool, dealer1, "CAMRY120", "Toyota", "Camry", 120)
	addVehicle(t, pool, dealer1, "CIVIC30", "Honda", "Civic", 30)
	addVehicle(t, pool, dealer1, "COROLLA91", "Toyota", "Corolla", 91)
	addVehicle(t, pool, dealer2, "ROGUE200", "Nissan", "Rogue", 200)
	srv := apiServer(t, pool)

	got := listVehicles(t, srv.URL, dealer1, "")

	if vins(got) != "CAMRY120,COROLLA91,CIVIC30" {
		t.Errorf("vehicles = %s, want dealer 1's three, oldest first", vins(got))
	}
	if got.AgingCount != 2 {
		t.Errorf("aging_count = %d, want 2", got.AgingCount)
	}
	first := got.Items[0]
	if first.ID == "" || first.Make != "Toyota" || first.StockedOn != "2026-08-20" || first.AgeDays != 120 || !first.IsAging || first.LatestAction != nil {
		t.Errorf("first vehicle = %+v", first)
	}
}

func TestAC2FiltersIgnoreCaseCombineAndIncludeBounds(t *testing.T) {
	pool := testDB(t)
	addVehicle(t, pool, dealer1, "CAMRY120", "Toyota", "Camry", 120)
	addVehicle(t, pool, dealer1, "CAMRY30", "Toyota", "Camry", 30)
	addVehicle(t, pool, dealer1, "COROLLA91", "Toyota", "Corolla", 91)
	addVehicle(t, pool, dealer1, "CIVIC29", "Honda", "Civic", 29)
	srv := apiServer(t, pool)

	tests := []struct {
		query string
		want  string
	}{
		{"?make=tOyOtA", "CAMRY120,COROLLA91,CAMRY30"},
		{"?model=CAMRY", "CAMRY120,CAMRY30"},
		{"?make=toyota&model=corolla", "COROLLA91"},
		{"?make=honda&model=camry", ""},
		{"?min_age_days=30&max_age_days=91", "COROLLA91,CAMRY30"},
		{"?min_age_days=120", "CAMRY120"},
		{"?max_age_days=29", "CIVIC29"},
	}
	for _, tt := range tests {
		got := listVehicles(t, srv.URL, dealer1, tt.query)
		if vins(got) != tt.want {
			t.Errorf("%s: vehicles = %q, want %q", tt.query, vins(got), tt.want)
		}
		if got.AgingCount != 2 {
			t.Errorf("%s: aging_count = %d, want 2 whatever the filters", tt.query, got.AgingCount)
		}
	}
}

func TestAC3AgingStartsOnDay91(t *testing.T) {
	pool := testDB(t)
	for _, age := range []int{89, 90, 91, 92} {
		addVehicle(t, pool, dealer1, "AGE"+strings.Repeat("X", age-88), "Ford", "Escape", age)
	}
	srv := apiServer(t, pool)

	got := listVehicles(t, srv.URL, dealer1, "")

	want := map[int]bool{92: true, 91: true, 90: false, 89: false}
	for _, v := range got.Items {
		if v.IsAging != want[v.AgeDays] {
			t.Errorf("age_days %d: is_aging = %v, want %v", v.AgeDays, v.IsAging, want[v.AgeDays])
		}
	}
	if len(got.Items) != 4 || got.AgingCount != 2 {
		t.Errorf("got %d vehicles and aging_count %d, want 4 and 2", len(got.Items), got.AgingCount)
	}
}

func TestAC4AgingOnlyReturnsAgingStockOldestFirst(t *testing.T) {
	pool := testDB(t)
	addVehicle(t, pool, dealer1, "D91", "Kia", "Sorento", 91)
	addVehicle(t, pool, dealer1, "D90", "Kia", "Sorento", 90)
	addVehicle(t, pool, dealer1, "D300", "Kia", "Sorento", 300)
	addVehicle(t, pool, dealer1, "D150", "Kia", "Sorento", 150)
	srv := apiServer(t, pool)

	got := listVehicles(t, srv.URL, dealer1, "?aging=true")

	if vins(got) != "D300,D150,D91" {
		t.Errorf("vehicles = %s, want D300,D150,D91", vins(got))
	}
}

func TestAC5EmptyResultIsAnEmptyArray(t *testing.T) {
	pool := testDB(t)
	addVehicle(t, pool, dealer1, "OLD", "Ford", "F-150", 200)
	srv := apiServer(t, pool)

	resp, b := do(t, "GET", srv.URL+"/api/v1/dealerships/"+dealer1+"/vehicles?make=Tesla", "", nil)

	if resp.StatusCode != 200 {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if strings.TrimSpace(string(b)) != `{"items":[],"aging_count":1}` {
		t.Errorf("body = %s, want items [] and the real aging_count", b)
	}
}

func TestAC6SavedActionIsListedAndSurvivesRestart(t *testing.T) {
	pool := testDB(t)
	id := addVehicle(t, pool, dealer1, "OLD", "Ford", "F-150", 200)
	srv := apiServer(t, pool)

	status, b := saveAction(t, srv.URL, dealer1, id, `{"action_type":"PRICE_REDUCTION_PLANNED","note":"cut 5%","created_by":"lan"}`)
	if status != 201 {
		t.Fatalf("status = %d, want 201; body %s", status, b)
	}
	var saved struct{ ID string }
	if err := json.Unmarshal(b, &saved); err != nil || saved.ID == "" {
		t.Fatalf("body = %s, want the saved action with an id", b)
	}

	got := listVehicles(t, srv.URL, dealer1, "")
	la := got.Items[0].LatestAction
	if la == nil || la.ID != saved.ID || la.ActionType != "PRICE_REDUCTION_PLANNED" || la.Note != "cut 5%" || la.CreatedBy != "lan" {
		t.Errorf("latest_action = %+v, want the saved action", la)
	}

	// Restart: a new pool and a new server over the same database.
	srv.Close()
	pool.Close()
	restarted := apiServer(t, testPoolWithoutReset(t))
	got = listVehicles(t, restarted.URL, dealer1, "")
	if la := got.Items[0].LatestAction; la == nil || la.ID != saved.ID {
		t.Errorf("after restart latest_action = %+v, want %s", la, saved.ID)
	}
}

// testPoolWithoutReset reconnects without emptying the tables.
func testPoolWithoutReset(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Connect(context.Background(), os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("reconnect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestAC7ActionOnVehicleThatIsNotAgingIsRejected(t *testing.T) {
	pool := testDB(t)
	id := addVehicle(t, pool, dealer1, "D90", "Ford", "Escape", 90)
	srv := apiServer(t, pool)

	status, b := saveAction(t, srv.URL, dealer1, id, `{"action_type":"HOLD","created_by":"lan"}`)

	if status != 422 || !strings.Contains(string(b), `"VEHICLE_NOT_AGING"`) {
		t.Errorf("status = %d, body %s; want 422 VEHICLE_NOT_AGING", status, b)
	}
	if n := countActions(t, pool); n != 0 {
		t.Errorf("%d actions saved, want 0", n)
	}
}

func TestAC8UnknownOrForeignIDsAreNotFound(t *testing.T) {
	pool := testDB(t)
	own := addVehicle(t, pool, dealer1, "OWN", "Ford", "F-150", 200)
	foreign := addVehicle(t, pool, dealer2, "FOREIGN", "Nissan", "Rogue", 200)
	srv := apiServer(t, pool)
	body := `{"action_type":"HOLD","created_by":"lan"}`

	tests := []struct {
		name   string
		method string
		path   string
	}{
		{"list for an unknown dealership", "GET", "/api/v1/dealerships/" + unknown + "/vehicles"},
		{"list for a malformed dealership ID", "GET", "/api/v1/dealerships/abc/vehicles"},
		{"save on an unknown vehicle", "POST", "/api/v1/dealerships/" + dealer1 + "/vehicles/" + unknown + "/actions"},
		{"save on another dealership's vehicle", "POST", "/api/v1/dealerships/" + dealer1 + "/vehicles/" + foreign + "/actions"},
		{"save under an unknown dealership", "POST", "/api/v1/dealerships/" + unknown + "/vehicles/" + own + "/actions"},
		{"save with a malformed vehicle ID", "POST", "/api/v1/dealerships/" + dealer1 + "/vehicles/not-a-uuid/actions"},
	}
	for _, tt := range tests {
		resp, b := do(t, tt.method, srv.URL+tt.path, body, nil)
		if resp.StatusCode != 404 || !strings.Contains(string(b), `"NOT_FOUND"`) {
			t.Errorf("%s: status = %d, body %s; want 404 NOT_FOUND", tt.name, resp.StatusCode, b)
		}
	}
	if n := countActions(t, pool); n != 0 {
		t.Errorf("%d actions saved, want 0", n)
	}
}

func TestAC9InvalidInputIsRejectedWithFieldErrors(t *testing.T) {
	pool := testDB(t)
	id := addVehicle(t, pool, dealer1, "OLD", "Ford", "F-150", 200)
	srv := apiServer(t, pool)

	resp, b := do(t, "GET", srv.URL+"/api/v1/dealerships/"+dealer1+"/vehicles?min_age_days=-1", "", nil)
	if resp.StatusCode != 400 || !strings.Contains(string(b), `"min_age_days"`) {
		t.Errorf("list: status = %d, body %s; want 400 with a min_age_days error", resp.StatusCode, b)
	}

	status, b := saveAction(t, srv.URL, dealer1, id, `{"action_type":"DISCOUNT","note":"","created_by":""}`)
	if status != 400 || !strings.Contains(string(b), `"action_type"`) || !strings.Contains(string(b), `"created_by"`) {
		t.Errorf("save: status = %d, body %s; want 400 with action_type and created_by errors", status, b)
	}
	if n := countActions(t, pool); n != 0 {
		t.Errorf("%d actions saved, want 0", n)
	}
}

func TestAC10LatestActionIsTheMostRecent(t *testing.T) {
	pool := testDB(t)
	id := addVehicle(t, pool, dealer1, "OLD", "Ford", "F-150", 200)
	srv := apiServer(t, pool)

	for _, typ := range []string{"HOLD", "MARKETING_PROMOTION", "SEND_TO_AUCTION"} {
		if status, b := saveAction(t, srv.URL, dealer1, id, `{"action_type":"`+typ+`","created_by":"lan"}`); status != 201 {
			t.Fatalf("save %s: status = %d, body %s", typ, status, b)
		}
	}

	got := listVehicles(t, srv.URL, dealer1, "")
	if la := got.Items[0].LatestAction; la == nil || la.ActionType != "SEND_TO_AUCTION" {
		t.Errorf("latest_action = %+v, want SEND_TO_AUCTION", la)
	}
	if n := countActions(t, pool); n != 3 {
		t.Errorf("%d actions saved, want all 3 kept", n)
	}
}

func TestAC11DatabaseUnavailableReturns503(t *testing.T) {
	// Nothing listens on port 1, so every connection attempt fails fast.
	pool, err := pgxpool.New(context.Background(), "postgres://inventory@127.0.0.1:1/inventory?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	srv := apiServer(t, pool)

	tests := []struct {
		name, method, path, body string
	}{
		{"list", "GET", "/api/v1/dealerships/" + dealer1 + "/vehicles", ""},
		{"save", "POST", "/api/v1/dealerships/" + dealer1 + "/vehicles/" + unknown + "/actions", `{"action_type":"HOLD","created_by":"lan"}`},
		{"readyz", "GET", "/readyz", ""},
	}
	for _, tt := range tests {
		resp, b := do(t, tt.method, srv.URL+tt.path, tt.body, nil)
		if resp.StatusCode != 503 || !strings.Contains(string(b), `"SERVICE_UNAVAILABLE"`) {
			t.Errorf("%s: status = %d, body %s; want 503 SERVICE_UNAVAILABLE", tt.name, resp.StatusCode, b)
		}
		if resp.Header.Get("X-Request-Id") == "" {
			t.Errorf("%s: missing X-Request-Id", tt.name)
		}
	}
}
