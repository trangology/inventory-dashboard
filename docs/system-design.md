# Inventory Dashboard — system design

Dealership managers can filter stock, find vehicles on the lot for **more than 90 days** and record a decision. The latest action represents the current status. Earlier decisions remain in PostgreSQL.

## Architecture

### Current system

```mermaid
flowchart LR
    C["cURL client"] --> H["httpapi (driving adapter)"]
    H --> S["inventory.Service + aging rule (domain)"]
    S --> P{{"Repository port"}}
    R["postgres.Repository (driven adapter)"] -. implements .-> P
    R --> D[("PostgreSQL 16")]
```

- **[httpapi](../internal/adapter/httpapi/)** parses and validates HTTP input, and is the only place domain errors become status codes. Its middleware assigns request IDs, writes access logs, recovers from panics and applies a three-second deadline to inventory requests.
- **[inventory](../internal/domain/inventory/)** holds the aging rule, the use cases (list vehicles, log an action), the `Repository` port and the domain errors.
- **[postgres](../internal/adapter/postgres/)** implements `Repository` with pgx, applies migrations and the demo seed, and reports unreachable storage as `ErrUnavailable`.
- **[cmd/server](../cmd/server/main.go)** reads configuration from the environment, wires the pieces together and shuts down gracefully.

The domain owns the repository interface. Tests can supply a fake. `make check-deps` verifies that the domain imports no adapters, pgx, Goose or `net/http`.

The [cURL client](../scripts/demo.sh) calls the Go API directly. Anyone with access can supply a dealership ID and `created_by`. Use sample data only.

### Production target (not built)

```mermaid
flowchart TD
    C["Client"] --> G["API Gateway"]
    G -->|Sign-in and token renewal| A["Identity Service"]
    G -->|Routes to ready replicas| I["Inventory Service ×N"]
    I --> D[("PostgreSQL")]
```

- **Identity Service** authenticates users, manages dealership roles and issues short-lived tokens with dealership permissions.
- **API Gateway** routes sign-in requests and validates tokens on inventory requests. Missing or invalid credentials return `401`.
- **Inventory Service** checks permissions for the requested dealership and operation. It returns `403` for denied access and derives the action author from the verified identity.

For example, a manager could log actions at Riverside Motors but have read-only access at Hilltop Auto.

## Request flows

### List vehicles

```mermaid
sequenceDiagram
    participant C as Caller
    participant I as Inventory Service
    participant D as PostgreSQL
    C->>I: GET vehicles with filters
    I->>I: Validate filters
    alt Invalid filters
        I-->>C: 400 with field errors
    else Valid filters
        I->>D: Check whether dealership exists
        alt Unknown dealership
            D-->>I: No match
            I-->>C: 404
        else Dealership found
            I->>I: Calculate UTC date bounds
            I->>D: Fetch matches with latest actions
            D-->>I: Vehicles ordered oldest first
            I->>D: Count all aging vehicles at this dealership
            D-->>I: Aging count
            I-->>C: 200 with items and aging_count
        end
    end
    Note over I,D: Storage unavailable or deadline exceeded → 503
```

The [domain](../internal/domain/inventory/aging.go) counts calendar days from the stock date. Day 90 is regular stock. Day 91 qualifies. Selecting vehicles stocked on or before today minus 91 days allows an indexed date range scan and avoids a nightly update. The separate count preserves the dealership total even when filters return `items: []`.

### Log an action

```mermaid
sequenceDiagram
    participant C as Caller
    participant I as Inventory Service
    participant D as PostgreSQL
    C->>I: POST action
    I->>I: Validate action fields
    alt Invalid fields
        I-->>C: 400 with field errors
    else Valid fields
        I->>D: Find vehicle by dealership and vehicle ID
        D-->>I: Stock date or no match
        alt No match
            I-->>C: 404
        else In stock 90 days or less
            I-->>C: 422
        else Aging
            I->>D: Append action
            D-->>I: ID and timestamp
            I-->>C: 201 with saved action
        end
    end
    Note over I,D: 503 on storage failure. A write timeout can leave the outcome unknown.
```

The service rechecks eligibility on every write. Concurrent actions are both retained.

## Current API

Both routes start with `/api/v1/dealerships/{dealership_id}`. See [OpenAPI](../api/openapi.yaml) for payloads and limits.

| Route                                  | Result                                                                       |
|----------------------------------------|------------------------------------------------------------------------------|
| `GET /vehicles`                        | Each vehicle includes `age_days`, `is_aging` and nullable `latest_action`.   |
| `POST /vehicles/{vehicle_id}/actions`  | Returns the saved action. Only the latest action is exposed on reads.        |

`GET /healthz` and `GET /readyz` complete the four routes, served by Go's standard HTTP router.

Errors carry a code and message, plus field details for invalid input. Statuses cover invalid requests (400), missing or out-of-scope resources (404), ineligible vehicles (422), unexpected errors (500) and unavailable storage (503).

## Data model

```mermaid
erDiagram
    dealerships ||--o{ vehicles : stocks
    vehicles ||--o{ vehicle_actions : has
    dealerships {
        uuid id PK
        text name
    }
    vehicles {
        uuid id PK
        uuid dealership_id FK
        text vin UK
        text make
        text model
        int year
        date stocked_on
        timestamptz created_at
    }
    vehicle_actions {
        uuid id PK
        uuid vehicle_id FK
        text action_type "one of six types"
        text note "at most 500 characters"
        text created_by "1 to 100 characters"
        timestamptz created_at
    }
```

The [schema](../internal/adapter/postgres/migrations/00001_init.sql) enforces VIN uniqueness and checks action type, note length and author length. The [repository](../internal/adapter/postgres/repository.go) uses three main access paths.

| Query                               | Index                                                                                                                         |
|-------------------------------------|-------------------------------------------------------------------------------------------------------------------------------|
| Check dealership or vehicle         | UUID primary key. Vehicle lookup also checks dealership ownership.                                                            |
| List vehicles and count aging stock | `vehicles(dealership_id, stocked_on, id)` supports date ranges and stable ordering.                                           |
| Read latest action per vehicle      | `vehicle_actions(vehicle_id, created_at DESC, id DESC)` supports a lateral join limited to one row. ID breaks timestamp ties. |

## Technologies

| Technology                    | Why                                                                                                                                |
|-------------------------------|------------------------------------------------------------------------------------------------------------------------------------|
| Go 1.27 and `net/http`        | A static binary with standard-library routing for all four endpoints.                                                              |
| PostgreSQL 16                 | Relational data with foreign keys and check constraints. `gen_random_uuid()` is built in, and a date index serves the aging query. |
| pgx v5                        | Connection pooling and parameterized SQL without an ORM.                                                                           |
| Goose v3                      | Versioned plain-SQL migrations, embedded in the binary and applied at startup.                                                     |
| Docker Compose                | One command runs the API, PostgreSQL and a separate test database.                                                                 |
| OpenAPI 3.1 and a curl script | The brief allows a stubbed client. The contract is reviewable, and `demo.sh` doubles as a smoke test.                              |
| `log/slog` (JSON)             | Structured logs from the standard library, with no extra dependency.                                                               |
| Distroless, non-root image    | Runs without root privileges and omits build tools.                                                                                |

## Assumptions and trade-offs

Assumption IDs refer to the [implementation plan](plan.md).

| Plan    | Decision and impact                                                                                                                                                                     |
|---------|-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------|
| A1–A3   | Age uses UTC and reads are uncached, so changes are visible on the next request. For a dealership far from UTC, a vehicle can become aging a few hours before or after local midnight.  |
| A4–A5   | Seeded inventory contains only in-stock vehicles. Imports and sales need new workflows.                                                                                                 |
| A6–A8   | Six action types and an optional note capture decisions. Only aging vehicles accept new entries. History is append-only.                                                                |
| A9–A10  | The demo scopes queries by dealership but cannot verify callers or authors.                                                                                                             |
| A11–A12 | Exact case-insensitive make/model filters, inclusive age bounds and `aging=true` combine with AND. One response returns all matches. The design assumes a few hundred vehicles per lot. |
| A13     | PostgreSQL generates opaque UUIDs. Fixed demo IDs keep example requests repeatable.                                                                                                     |

## Reliability

Inventory requests have a three-second context deadline. New database connections default to a two-second timeout. The HTTP server limits read, write and idle times and allows ten seconds for graceful shutdown.

Storage outages and deadline failures map to `503`. Unexpected errors return `500` without internal details. A single insert is atomic, but PostgreSQL may commit before the service times out waiting for confirmation. Retrying can duplicate the action. A future implementation could store an idempotency key and the result together so retries return the original action.

## Observability

- **Logs.** JSON access logs include method, route, status, duration and request ID. The API echoes a valid `X-Request-Id` or generates one to correlate errors with requests.
- **Health.** `/healthz` checks the process. `/readyz` checks PostgreSQL within one second.
- **Planned.** Track request counts and latency by route, errors by status and actions by type. Trace requests from the gateway through service and database calls.

## Scaling

Measure latency and database load with representative inventory sizes and polling rates. PostgreSQL already filters by stock date. Pagination would limit age calculations and latest-action lookups to the requested page.

| If measurements show…                            | Next step                                                                                                         |
|--------------------------------------------------|-------------------------------------------------------------------------------------------------------------------|
| Large responses or expensive latest-action reads | Use a cursor over `(stocked_on, id)` to preserve oldest-first ordering.                                           |
| Slow filters or counts                           | Check query plans for a make/model index. If caching counts, invalidate on inventory changes and at UTC midnight. |
| Heavy polling                                    | Consider adding service instances and budget database connections across them.                                    |
| Growing history or dealership count              | Archive old actions while retaining the latest. Evaluate dealership partitioning.                                 |

> [!NOTE]
> As the system grows, consider introducing a **Load Balancer** to distribute traffic across multiple Inventory Service instances, improve availability and support rolling deployments. This capability may also be provided by the API Gateway or deployment platform.

## Extension points

Adapters can add infrastructure while preserving the existing business rules. A cache can wrap the repository, and a dashboard can call the same API. Dealer events for intake and sales would require new domain use cases. A transactional outbox could store pending events alongside saved actions for later publication.

## How GenAI assisted the design

I used Claude to separate requirements from assumptions, compare alternatives and review the plan. Two design reviews changed the implementation.

- **Dependency direction.** The first proposal put SQL and pgx in the domain. Reviewing the boundaries led to a domain-owned repository interface and a PostgreSQL adapter.
- **Empty searches.** A count attached to result rows disappears when no vehicles match. A separate query preserves the dealership-wide count.

The [collaboration log](ai-collaboration-log.md) records these decisions and the [README](../README.md) covers implementation reviews and demo results. Production identity and routing remain untested.
