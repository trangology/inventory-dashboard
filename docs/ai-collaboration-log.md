# AI collaboration log

Working notes from building this service with an AI assistant (Claude). Each
entry records the direction I gave, what review uncovered, what changed, and
how it was verified. The README's AI Collaboration Narrative tells two of
these in full.

## Design phase

1. **Scope and stack.** Direction: Go, PostgreSQL via Docker Compose, read-only
   seeded data, a Markdown design document, a local git repo.
   Verified: recorded in `docs/system-design.md`.

2. **"Follow Go conventions; don't borrow other languages'."** Found: the first
   design used Java/Spring-style layers (controller, service, repository) and
   an `AgingPolicy` class. Changed: Go packages organised by what they do, and
   plain functions for the aging rule (`internal/domain/inventory/aging.go`).
   Verified: layout review; `gofmt` and `go vet` clean.

3. **"Why not hexagonal architecture?"** Found: the domain package would have
   imported pgx and held SQL. Changed: the domain declares a `Repository` port;
   the `postgres` adapter implements it. Verified: `make check-deps` (the
   domain imports no adapter, pgx, goose or `net/http`) and unit tests of the
   aging rule against an in-memory fake (`service_test.go`).

4. **"Think in terms of a scalable repo."** Changed: visible `domain/` and
   `adapter/` layers; future consumers, producers, caching and third-party
   clients are documented as extension points instead of empty folders.
   Verified: the Extension points section of the design document.

5. **Renamed `core` to `domain`.** Noted that in DDD terms this package also
   holds the use cases and the port. Verified: design document wording.

6. **"Should we assume managers must log in?"** Found: `createdBy` is untrusted
   free text and nothing stops one dealership reading another's stock.
   Designed bearer-JWT validation with an external identity provider assumed.
   Later deferred (entry 8); recorded as the main known gap.

7. **"Build one working dashboard screen; real-time means load plus every 15
   seconds."** Added a dashboard and a precise refresh rule. Later dropped in
   favour of the brief's stubbed client (entry 15).

8. **"Move optional infrastructure behind the core workflow."** Found: the
   plan built JWTs, authorization, Prometheus and three extra endpoints before
   the core list-and-save flow. Changed: those became stretch items S1-S3;
   dependencies went from four to two. Verified: step order and acceptance
   criteria.

9. **"Is the dashboard an SPA or server-rendered?"** Chose a client-rendered
   page using the same JSON API. Dropped with the dashboard (entry 15).

10. **"Call the store a repository."** Renamed the port to
    `inventory.Repository`, implemented by `postgres.Repository`.
    Verified: the build.

11. **"Use realistic IDs, not 1, 2, 3."** Changed: every ID is a
    PostgreSQL-generated UUID; seeded records have fixed UUIDs so demo commands
    stay stable. Verified: end-to-end tests use UUID paths; a malformed ID
    returns 404 (`TestAC8UnknownOrForeignIDsAreNotFound`).

12. **"Simplify pagination or fix the empty-page case."** Found: with
    `count(*) OVER()`, a page with zero rows carries no total, and showing an
    aging count needed a second request. Changed: no pagination; the list
    returns `{items, agingCount}` with the count from its own query, and an
    empty result is `"items":[]`, never `null`. Verified:
    `TestAC2FiltersIgnoreCaseCombineAndIncludeBounds` (count ignores filters),
    `TestAC5EmptyResultIsAnEmptyArray`, `TestListEncodesEmptyResultAsArray`.

13. **"Make the refresh behaviour precise."** Defined polling and
    newest-response-wins for the dashboard. Dropped with the dashboard
    (entry 15); the API needs nothing more, since every request reads the
    database.

14. **"Do we need indexes?"** Reviewed every query. Kept
    `vehicles (dealership_id, stocked_on, id)` and
    `vehicle_actions (vehicle_id, created_at DESC, id DESC)`; dropped a planned
    make/model index as unjustified at one dealership's size. Verified:
    `EXPLAIN` on the seeded data uses both indexes for the list query.

15. **"No large-dataset test now; drop the dashboard."** The brief's backend
    option allows a stubbed client. Changed: the client side is the OpenAPI
    contract plus `scripts/demo.sh`, which doubles as a smoke test.
    Verified: `make demo` and an OpenAPI lint.

## Implementation phase

16. **201 without a `Location` header.** Found while writing the save handler:
    the plan said `201 + Location`, but there is no endpoint to read a single
    action (history is stretch item S3), so the header would point at a URL
    that returns 404. Changed: `201` with the saved action in the body, no
    `Location`. Verified: `TestLogActionCreated` asserts the exact body; the
    OpenAPI contract documents no `Location`.

17. **Keeping the HTTP adapter free of the database driver.** Found while
    mapping errors: turning "database down" into `503` inside `httpapi` would
    have meant importing pgx there, breaking the dependency rule from entry 3.
    Changed: the domain declares `ErrUnavailable`; the `postgres` adapter wraps
    connection failures, timeouts and server shutdowns in it; `httpapi` maps it
    to `503`. Verified: `TestErrorResponses` (503 cases) and
    `TestAC11DatabaseUnavailableReturns503`.

18. **Align the project with Go 1.27.** The requested upgrade exposed a
    mismatch between the local Go 1.27.5 SDK and the module, container build
    and test image targeting Go 1.24. Raised the module minimum to 1.27.0,
    selected golang:1.27 for both containers and updated the setup docs.
    On macOS with Go 1.27.5, go mod tidy -diff, go build ./..., make lint
    and ./scripts/local.sh test passed. The Compose configuration validated.
    Docker Compose with Go 1.27.5 and PostgreSQL 16 passed the image build,
    make test and all 15 demo checks. The saved action persisted across an
    app restart. With the database stopped, readiness and the inventory list
    returned 503. Readiness recovered when PostgreSQL restarted.

19. **Add an API gateway and load balancing before the Inventory Service.**
    The original diagram showed only the local request path. The revised
    design separates gateway policy from routing to ready replicas and
    describes database outages and unsafe retries of action submissions.
    Checked the proposed flow against the existing readiness, request ID
    and action handlers. The production components remain design-only.

20. **Clarify role access and shorten the design.** Added a proposed Identity
    Service for sign-in and dealership roles. The gateway validates tokens
    and Inventory enforces permissions. Checked the diagrams and links.
    The local demo still accepts an unverified author.

21. **Review the revised design.** The draft guaranteed that a timed-out
    write saved nothing. The insert can commit before confirmation arrives,
    so the action diagram and reliability section now explain the uncertain
    outcome and duplicate retry risk. The revised production target assigns
    load balancing to the gateway or platform. Verified the insert path,
    parsed all five Mermaid diagrams and checked all 12 local links.

22. **Use snake_case for JSON fields.** Updated request and response tags,
    action validation errors, the contract and client examples. Query
    parameters keep their existing names. Integration tests exposed a test
    decoder that relied on implicit Go field matching. Explicit tags fixed
    it. The build, make lint, race-enabled PostgreSQL suite, OpenAPI lint
    and all 15 demo checks passed.

23. **Use snake_case for query parameters.** Renamed the two age bounds to
    `min_age_days` and `max_age_days` in the parser, validation errors and
    API contract. Clients using the old names will receive unfiltered ages.
    Lint, OpenAPI validation, race-enabled PostgreSQL tests and all 15 demo
    checks passed. A reversed range reported the new field names.

24. **Align API naming with the JSON fields.** Changed route placeholders,
    OpenAPI operation IDs and reusable component names to snake_case.
    Concrete URL paths stay the same. Generated clients may need updates.
    Go identifiers and OpenAPI keywords retain their conventions. Verified
    with Go and OpenAPI lint, the race-enabled suite and all 15 demo checks.
