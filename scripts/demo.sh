#!/usr/bin/env bash
# Walks the main workflow with curl against a running service and the seeded
# demo data. Prints each request and response, checks each status code, and
# exits non-zero if any check fails. Safe to re-run: actions are only added.
#
# Usage: BASE_URL=http://localhost:8080 scripts/demo.sh   (or: make demo)
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
DEALERSHIP="3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90"    # Riverside Motors (seeded)
AGING_VEHICLE="5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13" # in stock 120 days
FRESH_VEHICLE="e7d1a9b3-2c4f-4e8a-9b5d-6f1c3a7e2d40" # in stock 30 days
API="$BASE_URL/api/v1/dealerships/$DEALERSHIP"

checks=0
failures=0
body=""

# check <description> <expected status> <curl arguments...>
check() {
  local description=$1 expected=$2
  shift 2
  echo
  echo "== $description"
  echo "\$ curl $*"
  local out status
  out=$(curl -sS -w $'\n%{http_code}' "$@")
  status=${out##*$'\n'}
  body=${out%$'\n'*}
  echo "$body"
  checks=$((checks + 1))
  if [[ $status == "$expected" ]]; then
    echo "-> $status, as expected"
  else
    echo "-> $status, expected $expected  FAIL"
    failures=$((failures + 1))
  fi
}

# expect_body <description> <substring>: the last response body must contain substring.
expect_body() {
  checks=$((checks + 1))
  if [[ $body == *"$2"* ]]; then
    echo "-> $1"
  else
    echo "-> FAIL: $1 (missing $2)"
    failures=$((failures + 1))
  fi
}

check "Service is ready" 200 "$BASE_URL/readyz"

check "List the dealership's vehicles, oldest first, with the aging count" 200 "$API/vehicles"
expect_body "response has aging_count" '"aging_count":'

check "Filter by make (case-insensitive)" 200 "$API/vehicles?make=toyota"

check "Filter by days in stock (60 to 120, inclusive)" 200 "$API/vehicles?min_age_days=60&max_age_days=120"

check "Aging stock only" 200 "$API/vehicles?aging=true"
expect_body "response lists aging vehicles" '"is_aging":true'

check "A filter that matches nothing returns an empty list" 200 "$API/vehicles?make=Tesla"
expect_body "items is an empty array" '"items":[]'

check "Log an action on an aging vehicle" 201 -X POST "$API/vehicles/$AGING_VEHICLE/actions" \
  -H 'Content-Type: application/json' \
  -d '{"action_type":"PRICE_REDUCTION_PLANNED","note":"Demo: cut the price 5%","created_by":"Demo Manager"}'
action_id=$(sed -n 's/.*"id":"\([^"]*\)".*/\1/p' <<<"$body")

check "The new action is now the vehicle's latest action" 200 "$API/vehicles?aging=true"
expect_body "latest_action is the action just logged" "\"id\":\"$action_id\""

check "Logging an action on a vehicle that is not aging is rejected" 422 -X POST "$API/vehicles/$FRESH_VEHICLE/actions" \
  -H 'Content-Type: application/json' \
  -d '{"action_type":"HOLD","created_by":"Demo Manager"}'

check "A malformed vehicle ID is not found" 404 -X POST "$API/vehicles/not-a-uuid/actions" \
  -H 'Content-Type: application/json' \
  -d '{"action_type":"HOLD","created_by":"Demo Manager"}'

check "An invalid body is rejected with field errors" 400 -X POST "$API/vehicles/$AGING_VEHICLE/actions" \
  -H 'Content-Type: application/json' \
  -d '{"action_type":"DISCOUNT","created_by":""}'

echo
if ((failures > 0)); then
  echo "$failures of $checks checks FAILED"
  exit 1
fi
echo "All $checks checks passed"
