# Intelligent Inventory Dashboard

A dealership manager can use this Go and PostgreSQL API to find vehicles that have been on the lot for more than 90 days, review the latest action on each vehicle, and record what to do next.

The [cURL demo](scripts/demo.sh) acts as the client. It walks through the workflow and checks the responses. There is no browser dashboard.

See the [system design](docs/system-design.md) for architecture diagrams, request flows, the data model and scaling trade-offs.

## Quick start

```sh
git clone https://github.com/trangology/inventory-dashboard.git
cd inventory-dashboard
```

Choose one setup. Both start the API on port 8080, apply migrations and load sample data.

### Docker Compose

With Docker running and the Compose plugin installed, run these commands from the project root.

```sh
docker compose build
docker compose up
```

Compose publishes PostgreSQL on host port 5433. Run `docker compose down` to stop the services. The named volume retains your data.

### Local Go and PostgreSQL

Install Go 1.27 or later and put `go`, `initdb`, `pg_ctl` and `psql` on your PATH. Run as a regular user in a Bash shell.

```sh
./scripts/local.sh
```

The script starts a dedicated PostgreSQL instance on a private Unix socket. It stores data in the ignored `.local-db/` directory. Press Ctrl+C to stop both processes.

### Try the demo

Once the API is ready, open a second terminal in the project root. The demo uses Bash, Make and cURL.

```sh
curl -fsS http://localhost:8080/readyz
make demo
```

The demo lists Riverside Motors’ inventory, filters it, records a planned price reduction and checks that the new action appears on the next read. It also exercises invalid requests. Each run adds an action to the sample data.

## Explore the API

A vehicle stocked today is **0 days old**. The API compares UTC calendar dates. Day 90 is still regular stock. On **day 91**, the vehicle appears in the aging list and becomes eligible for actions.

Use these sample IDs with either setup. Run the requests in the same shell.

```sh
dealer=3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90
vehicle=5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13
vehicles="http://localhost:8080/api/v1/dealerships/$dealer/vehicles"

curl -sS "$vehicles?aging=true"
```

Results appear oldest first. Combine `make` and `model` for case-insensitive exact matches, or set inclusive bounds with `minAgeDays` and `maxAgeDays`. All filters apply together.

**Why can an empty list have a positive count?** The filters narrow `items`, while `agingCount` always covers the entire dealership. A manager can filter by make and still see how many vehicles need attention across the lot.

```sh
curl -sS -i "$vehicles/$vehicle/actions" \
  -H 'Content-Type: application/json' \
  -d '{"actionType":"HOLD","createdBy":"Demo Manager","note":"Review on Friday"}'

curl -sS "$vehicles?aging=true"
```

A successful write returns `201` with the saved action. Find its ID under the vehicle’s `latestAction` on the next read. The API keeps prior actions in PostgreSQL but exposes only the latest one.

| Status | Meaning |
| --- | --- |
| 400 | Invalid filters or request body |
| 404 | The resource was not found in the requested dealership |
| 422 | The vehicle has been in stock for 90 days or fewer |
| 503 | The database is unavailable |

See the [OpenAPI contract](api/openapi.yaml) for all action types, field limits and response examples. Use `GET /healthz` to check the process and `GET /readyz` to check database connectivity.

**Local demo only.** The API has no authentication or access controls. Anyone with access can supply a dealership ID and a free-text `createdBy` value. Use sample data on a trusted machine.

## Tests

| Environment | Command | Coverage |
| --- | --- | --- |
| Docker Compose and Make | `make test` | Race-enabled suite with a dedicated PostgreSQL test database |
| Local Go, PostgreSQL and Make | `./scripts/local.sh test` | Same suite. Stop the local server first because the script starts the same database cluster. |
| Go only | `go test ./...` | Skips tests that require `TEST_DATABASE_URL` when it is unset |
| Go and Make | `make lint` | Formatting, dependency boundaries and Go vet |

Only point `TEST_DATABASE_URL` at a disposable test database. The integration tests clear its tables.

## Code guide

- [Server](cmd/server/main.go) reads configuration, runs migrations and connects the HTTP handlers to PostgreSQL.
- [Inventory domain](internal/domain/inventory) defines the aging rule, use cases and repository interface.
- [HTTP adapter](internal/adapter/httpapi) validates requests and maps domain errors to HTTP responses.
- [PostgreSQL adapter](internal/adapter/postgres) contains queries, migrations and seed data.

## AI Collaboration Narrative

### Keeping database errors out of the business logic

I asked the assistant to use hexagonal architecture. During review we found that the proposed domain package would import pgx and contain SQL. The same issue came up when deciding how the HTTP layer should recognize a database outage.

We moved SQL behind a repository interface owned by the domain. The PostgreSQL adapter translates connection failures into `ErrUnavailable`, which the HTTP handler maps to `503`. The dependency check in `make lint` guards the domain boundary. `TestAC11DatabaseUnavailableReturns503` checks the response a client sees.

### Making the client demo verify a saved action

I chose the backend option and asked to drop the dashboard. While reviewing the proposed save response, we found that its `Location` header would direct the client to a single-action endpoint that did not exist.

We kept the response useful by returning the saved action in the `201` body and omitting the header. The demo reads the returned ID, fetches inventory again and checks it against `latestAction`. `TestAC6SavedActionIsListedAndSurvivesRestart` also checks persistence after a restart.

The [collaboration log](docs/ai-collaboration-log.md) records the design decisions and implementation reviews.

## Verification results

A fresh local clone of commit `69b5a96` passed the build, lint, race-enabled tests and **all 15 demo checks** on Apple Silicon macOS. This run used the native setup.

A separate Docker Compose run verified the Go 1.27 upgrade with Go 1.27.5 on Linux ARM64 and PostgreSQL 16. The image build, race-enabled tests and all 15 demo checks passed. The saved action survived an app restart. With PostgreSQL stopped, both `/readyz` and the inventory list returned `503`. Readiness recovered after PostgreSQL restarted.

<details>
<summary>Fresh clone, build and test output</summary>

The checks ran in a temporary checkout created with `git clone --no-local . "$dest"`. The commands were `go build ./...`, `make lint` and `./scripts/local.sh test`.

```text
69b5a96
go version go1.27.5 darwin/arm64
pg_ctl (PostgreSQL) 18.4 (Homebrew)
go build ./... passed
dependency rule OK: internal/domain imports no adapter, pgx, goose or net/http
go vet ./...
waiting for server to start.... done
server started
CREATE DATABASE
go test -race -count=1 ./...
?   	github.com/trangology/inventory-dashboard/cmd/server	[no test files]
ok  	github.com/trangology/inventory-dashboard/internal/adapter/httpapi	1.572s
?   	github.com/trangology/inventory-dashboard/internal/adapter/postgres	[no test files]
ok  	github.com/trangology/inventory-dashboard/internal/domain/inventory	1.410s
waiting for server to shut down.... done
server stopped
```

</details>

<details>
<summary>Full make demo transcript from the same macOS checkout</summary>

```text
BASE_URL=http://localhost:8080 ./scripts/demo.sh

== Service is ready
$ curl http://localhost:8080/readyz
{"status":"ok"}

-> 200, as expected

== List the dealership's vehicles, oldest first, with the aging count
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles
{"items":[{"id":"bf5096ba-617d-4ca0-a130-fcc3f35cd481","vin":"DEMOA000000000012","make":"Kia","model":"Sorento","year":2022,"stockedOn":"2026-02-13","ageDays":310,"isAging":true,"latestAction":{"id":"1c2d3e4f-5061-4b72-9c83-d4e5f6071829","actionType":"SEND_TO_AUCTION","note":"Book for next month's auction","createdBy":"Seed data","createdAt":"2026-12-19T03:15:09.831277Z"}},{"id":"0c3dc7f6-e1f4-40d6-8f40-cff292deb747","vin":"DEMOA000000000007","make":"Ford","model":"F-150","year":2021,"stockedOn":"2026-06-03","ageDays":200,"isAging":true,"latestAction":{"id":"0b1c2d3e-4f50-4a61-8b72-c3d4e5f60718","actionType":"PRICE_REDUCTION_PLANNED","note":"Drop the price 5% this week","createdBy":"Seed data","createdAt":"2026-12-17T03:15:09.831277Z"}},{"id":"f756f114-2fd9-4beb-8288-b174677771f4","vin":"DEMOA000000000016","make":"Chevrolet","model":"Malibu","year":2022,"stockedOn":"2026-06-23","ageDays":180,"isAging":true,"latestAction":null},{"id":"1b22c610-db5c-4df9-ae0c-2061fd60b7d5","vin":"DEMOA000000000008","make":"Hyundai","model":"Tucson","year":2023,"stockedOn":"2026-07-23","ageDays":150,"isAging":true,"latestAction":{"id":"2d3e4f50-6172-4c83-ad94-e5f60718293a","actionType":"MARKETING_PROMOTION","note":"Feature in the weekend ad","createdBy":"Seed data","createdAt":"2026-12-18T03:15:09.831277Z"}},{"id":"77ef90af-c1df-4ff2-9448-fd859691fc17","vin":"DEMOA000000000015","make":"Mazda","model":"Mazda3","year":2023,"stockedOn":"2026-08-12","ageDays":130,"isAging":true,"latestAction":null},{"id":"5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13","vin":"DEMOA000000000001","make":"Toyota","model":"Camry","year":2023,"stockedOn":"2026-08-22","ageDays":120,"isAging":true,"latestAction":null},{"id":"b5341ea1-942d-4b09-a9dc-00aa2f1fad9d","vin":"DEMOA000000000018","make":"Honda","model":"Civic","year":2023,"stockedOn":"2026-09-11","ageDays":100,"isAging":true,"latestAction":null},{"id":"2ea4420b-a121-4deb-ba05-74b6aafd493f","vin":"DEMOA000000000020","make":"Chevrolet","model":"Equinox","year":2023,"stockedOn":"2026-09-13","ageDays":98,"isAging":true,"latestAction":null},{"id":"0076739c-dd64-4fa8-8a0a-7c4501647f82","vin":"DEMOA000000000009","make":"Mazda","model":"CX-5","year":2022,"stockedOn":"2026-09-16","ageDays":95,"isAging":true,"latestAction":null},{"id":"4b9223a1-4647-457e-ad82-78f06ccda775","vin":"DEMOA000000000006","make":"Ford","model":"Escape","year":2022,"stockedOn":"2026-09-19","ageDays":92,"isAging":true,"latestAction":null},{"id":"e6f155eb-03ef-4c2b-83e6-b0c4c36af9c7","vin":"DEMOA000000000005","make":"Honda","model":"CR-V","year":2023,"stockedOn":"2026-09-20","ageDays":91,"isAging":true,"latestAction":null},{"id":"a4235e1b-7050-4680-8267-34871592a9a2","vin":"DEMOA000000000004","make":"Toyota","model":"RAV4","year":2023,"stockedOn":"2026-09-21","ageDays":90,"isAging":false,"latestAction":null},{"id":"a848a7c3-c645-48f5-9028-add23f692697","vin":"DEMOA000000000003","make":"Toyota","model":"Corolla","year":2022,"stockedOn":"2026-09-22","ageDays":89,"isAging":false,"latestAction":null},{"id":"49611dc3-097c-4321-b66f-27c0d36475dc","vin":"DEMOA000000000019","make":"Kia","model":"Sportage","year":2024,"stockedOn":"2026-10-06","ageDays":75,"isAging":false,"latestAction":null},{"id":"613fb52d-3227-4fdf-a1a5-064eb80e176d","vin":"DEMOA000000000013","make":"Ford","model":"Mustang","year":2023,"stockedOn":"2026-10-21","ageDays":60,"isAging":false,"latestAction":null},{"id":"cba49d06-ca56-4300-935d-f46a99fa9093","vin":"DEMOA000000000011","make":"Honda","model":"Accord","year":2024,"stockedOn":"2026-11-05","ageDays":45,"isAging":false,"latestAction":null},{"id":"e7d1a9b3-2c4f-4e8a-9b5d-6f1c3a7e2d40","vin":"DEMOA000000000002","make":"Honda","model":"Civic","year":2024,"stockedOn":"2026-11-20","ageDays":30,"isAging":false,"latestAction":null},{"id":"9413df2e-43ac-48b8-a6eb-f7020f598026","vin":"DEMOA000000000017","make":"Toyota","model":"RAV4","year":2024,"stockedOn":"2026-11-30","ageDays":20,"isAging":false,"latestAction":null},{"id":"e4184091-7509-4056-86d9-0be5b21a8b10","vin":"DEMOA000000000010","make":"Toyota","model":"Camry","year":2024,"stockedOn":"2026-12-10","ageDays":10,"isAging":false,"latestAction":null},{"id":"e7401454-bce2-4e7d-9592-635b023f401e","vin":"DEMOA000000000014","make":"Hyundai","model":"Elantra","year":2024,"stockedOn":"2026-12-15","ageDays":5,"isAging":false,"latestAction":null}],"agingCount":11}

-> 200, as expected
-> response has agingCount

== Filter by make (case-insensitive)
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles?make=toyota
{"items":[{"id":"5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13","vin":"DEMOA000000000001","make":"Toyota","model":"Camry","year":2023,"stockedOn":"2026-08-22","ageDays":120,"isAging":true,"latestAction":null},{"id":"a4235e1b-7050-4680-8267-34871592a9a2","vin":"DEMOA000000000004","make":"Toyota","model":"RAV4","year":2023,"stockedOn":"2026-09-21","ageDays":90,"isAging":false,"latestAction":null},{"id":"a848a7c3-c645-48f5-9028-add23f692697","vin":"DEMOA000000000003","make":"Toyota","model":"Corolla","year":2022,"stockedOn":"2026-09-22","ageDays":89,"isAging":false,"latestAction":null},{"id":"9413df2e-43ac-48b8-a6eb-f7020f598026","vin":"DEMOA000000000017","make":"Toyota","model":"RAV4","year":2024,"stockedOn":"2026-11-30","ageDays":20,"isAging":false,"latestAction":null},{"id":"e4184091-7509-4056-86d9-0be5b21a8b10","vin":"DEMOA000000000010","make":"Toyota","model":"Camry","year":2024,"stockedOn":"2026-12-10","ageDays":10,"isAging":false,"latestAction":null}],"agingCount":11}

-> 200, as expected

== Filter by days in stock (60 to 120, inclusive)
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles?minAgeDays=60&maxAgeDays=120
{"items":[{"id":"5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13","vin":"DEMOA000000000001","make":"Toyota","model":"Camry","year":2023,"stockedOn":"2026-08-22","ageDays":120,"isAging":true,"latestAction":null},{"id":"b5341ea1-942d-4b09-a9dc-00aa2f1fad9d","vin":"DEMOA000000000018","make":"Honda","model":"Civic","year":2023,"stockedOn":"2026-09-11","ageDays":100,"isAging":true,"latestAction":null},{"id":"2ea4420b-a121-4deb-ba05-74b6aafd493f","vin":"DEMOA000000000020","make":"Chevrolet","model":"Equinox","year":2023,"stockedOn":"2026-09-13","ageDays":98,"isAging":true,"latestAction":null},{"id":"0076739c-dd64-4fa8-8a0a-7c4501647f82","vin":"DEMOA000000000009","make":"Mazda","model":"CX-5","year":2022,"stockedOn":"2026-09-16","ageDays":95,"isAging":true,"latestAction":null},{"id":"4b9223a1-4647-457e-ad82-78f06ccda775","vin":"DEMOA000000000006","make":"Ford","model":"Escape","year":2022,"stockedOn":"2026-09-19","ageDays":92,"isAging":true,"latestAction":null},{"id":"e6f155eb-03ef-4c2b-83e6-b0c4c36af9c7","vin":"DEMOA000000000005","make":"Honda","model":"CR-V","year":2023,"stockedOn":"2026-09-20","ageDays":91,"isAging":true,"latestAction":null},{"id":"a4235e1b-7050-4680-8267-34871592a9a2","vin":"DEMOA000000000004","make":"Toyota","model":"RAV4","year":2023,"stockedOn":"2026-09-21","ageDays":90,"isAging":false,"latestAction":null},{"id":"a848a7c3-c645-48f5-9028-add23f692697","vin":"DEMOA000000000003","make":"Toyota","model":"Corolla","year":2022,"stockedOn":"2026-09-22","ageDays":89,"isAging":false,"latestAction":null},{"id":"49611dc3-097c-4321-b66f-27c0d36475dc","vin":"DEMOA000000000019","make":"Kia","model":"Sportage","year":2024,"stockedOn":"2026-10-06","ageDays":75,"isAging":false,"latestAction":null},{"id":"613fb52d-3227-4fdf-a1a5-064eb80e176d","vin":"DEMOA000000000013","make":"Ford","model":"Mustang","year":2023,"stockedOn":"2026-10-21","ageDays":60,"isAging":false,"latestAction":null}],"agingCount":11}

-> 200, as expected

== Aging stock only
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles?aging=true
{"items":[{"id":"bf5096ba-617d-4ca0-a130-fcc3f35cd481","vin":"DEMOA000000000012","make":"Kia","model":"Sorento","year":2022,"stockedOn":"2026-02-13","ageDays":310,"isAging":true,"latestAction":{"id":"1c2d3e4f-5061-4b72-9c83-d4e5f6071829","actionType":"SEND_TO_AUCTION","note":"Book for next month's auction","createdBy":"Seed data","createdAt":"2026-12-19T03:15:09.831277Z"}},{"id":"0c3dc7f6-e1f4-40d6-8f40-cff292deb747","vin":"DEMOA000000000007","make":"Ford","model":"F-150","year":2021,"stockedOn":"2026-06-03","ageDays":200,"isAging":true,"latestAction":{"id":"0b1c2d3e-4f50-4a61-8b72-c3d4e5f60718","actionType":"PRICE_REDUCTION_PLANNED","note":"Drop the price 5% this week","createdBy":"Seed data","createdAt":"2026-12-17T03:15:09.831277Z"}},{"id":"f756f114-2fd9-4beb-8288-b174677771f4","vin":"DEMOA000000000016","make":"Chevrolet","model":"Malibu","year":2022,"stockedOn":"2026-06-23","ageDays":180,"isAging":true,"latestAction":null},{"id":"1b22c610-db5c-4df9-ae0c-2061fd60b7d5","vin":"DEMOA000000000008","make":"Hyundai","model":"Tucson","year":2023,"stockedOn":"2026-07-23","ageDays":150,"isAging":true,"latestAction":{"id":"2d3e4f50-6172-4c83-ad94-e5f60718293a","actionType":"MARKETING_PROMOTION","note":"Feature in the weekend ad","createdBy":"Seed data","createdAt":"2026-12-18T03:15:09.831277Z"}},{"id":"77ef90af-c1df-4ff2-9448-fd859691fc17","vin":"DEMOA000000000015","make":"Mazda","model":"Mazda3","year":2023,"stockedOn":"2026-08-12","ageDays":130,"isAging":true,"latestAction":null},{"id":"5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13","vin":"DEMOA000000000001","make":"Toyota","model":"Camry","year":2023,"stockedOn":"2026-08-22","ageDays":120,"isAging":true,"latestAction":null},{"id":"b5341ea1-942d-4b09-a9dc-00aa2f1fad9d","vin":"DEMOA000000000018","make":"Honda","model":"Civic","year":2023,"stockedOn":"2026-09-11","ageDays":100,"isAging":true,"latestAction":null},{"id":"2ea4420b-a121-4deb-ba05-74b6aafd493f","vin":"DEMOA000000000020","make":"Chevrolet","model":"Equinox","year":2023,"stockedOn":"2026-09-13","ageDays":98,"isAging":true,"latestAction":null},{"id":"0076739c-dd64-4fa8-8a0a-7c4501647f82","vin":"DEMOA000000000009","make":"Mazda","model":"CX-5","year":2022,"stockedOn":"2026-09-16","ageDays":95,"isAging":true,"latestAction":null},{"id":"4b9223a1-4647-457e-ad82-78f06ccda775","vin":"DEMOA000000000006","make":"Ford","model":"Escape","year":2022,"stockedOn":"2026-09-19","ageDays":92,"isAging":true,"latestAction":null},{"id":"e6f155eb-03ef-4c2b-83e6-b0c4c36af9c7","vin":"DEMOA000000000005","make":"Honda","model":"CR-V","year":2023,"stockedOn":"2026-09-20","ageDays":91,"isAging":true,"latestAction":null}],"agingCount":11}

-> 200, as expected
-> response lists aging vehicles

== A filter that matches nothing returns an empty list
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles?make=Tesla
{"items":[],"agingCount":11}

-> 200, as expected
-> items is an empty array

== Log an action on an aging vehicle
$ curl -X POST http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles/5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13/actions -H Content-Type: application/json -d {"actionType":"PRICE_REDUCTION_PLANNED","note":"Demo: cut the price 5%","createdBy":"Demo Manager"}
{"id":"4a6156da-5038-46e4-9710-f7a2b97818ff","actionType":"PRICE_REDUCTION_PLANNED","note":"Demo: cut the price 5%","createdBy":"Demo Manager","createdAt":"2026-12-20T03:15:14.9228Z"}

-> 201, as expected

== The new action is now the vehicle's latest action
$ curl http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles?aging=true
{"items":[{"id":"bf5096ba-617d-4ca0-a130-fcc3f35cd481","vin":"DEMOA000000000012","make":"Kia","model":"Sorento","year":2022,"stockedOn":"2026-02-13","ageDays":310,"isAging":true,"latestAction":{"id":"1c2d3e4f-5061-4b72-9c83-d4e5f6071829","actionType":"SEND_TO_AUCTION","note":"Book for next month's auction","createdBy":"Seed data","createdAt":"2026-12-19T03:15:09.831277Z"}},{"id":"0c3dc7f6-e1f4-40d6-8f40-cff292deb747","vin":"DEMOA000000000007","make":"Ford","model":"F-150","year":2021,"stockedOn":"2026-06-03","ageDays":200,"isAging":true,"latestAction":{"id":"0b1c2d3e-4f50-4a61-8b72-c3d4e5f60718","actionType":"PRICE_REDUCTION_PLANNED","note":"Drop the price 5% this week","createdBy":"Seed data","createdAt":"2026-12-17T03:15:09.831277Z"}},{"id":"f756f114-2fd9-4beb-8288-b174677771f4","vin":"DEMOA000000000016","make":"Chevrolet","model":"Malibu","year":2022,"stockedOn":"2026-06-23","ageDays":180,"isAging":true,"latestAction":null},{"id":"1b22c610-db5c-4df9-ae0c-2061fd60b7d5","vin":"DEMOA000000000008","make":"Hyundai","model":"Tucson","year":2023,"stockedOn":"2026-07-23","ageDays":150,"isAging":true,"latestAction":{"id":"2d3e4f50-6172-4c83-ad94-e5f60718293a","actionType":"MARKETING_PROMOTION","note":"Feature in the weekend ad","createdBy":"Seed data","createdAt":"2026-12-18T03:15:09.831277Z"}},{"id":"77ef90af-c1df-4ff2-9448-fd859691fc17","vin":"DEMOA000000000015","make":"Mazda","model":"Mazda3","year":2023,"stockedOn":"2026-08-12","ageDays":130,"isAging":true,"latestAction":null},{"id":"5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13","vin":"DEMOA000000000001","make":"Toyota","model":"Camry","year":2023,"stockedOn":"2026-08-22","ageDays":120,"isAging":true,"latestAction":{"id":"4a6156da-5038-46e4-9710-f7a2b97818ff","actionType":"PRICE_REDUCTION_PLANNED","note":"Demo: cut the price 5%","createdBy":"Demo Manager","createdAt":"2026-12-20T03:15:14.9228Z"}},{"id":"b5341ea1-942d-4b09-a9dc-00aa2f1fad9d","vin":"DEMOA000000000018","make":"Honda","model":"Civic","year":2023,"stockedOn":"2026-09-11","ageDays":100,"isAging":true,"latestAction":null},{"id":"2ea4420b-a121-4deb-ba05-74b6aafd493f","vin":"DEMOA000000000020","make":"Chevrolet","model":"Equinox","year":2023,"stockedOn":"2026-09-13","ageDays":98,"isAging":true,"latestAction":null},{"id":"0076739c-dd64-4fa8-8a0a-7c4501647f82","vin":"DEMOA000000000009","make":"Mazda","model":"CX-5","year":2022,"stockedOn":"2026-09-16","ageDays":95,"isAging":true,"latestAction":null},{"id":"4b9223a1-4647-457e-ad82-78f06ccda775","vin":"DEMOA000000000006","make":"Ford","model":"Escape","year":2022,"stockedOn":"2026-09-19","ageDays":92,"isAging":true,"latestAction":null},{"id":"e6f155eb-03ef-4c2b-83e6-b0c4c36af9c7","vin":"DEMOA000000000005","make":"Honda","model":"CR-V","year":2023,"stockedOn":"2026-09-20","ageDays":91,"isAging":true,"latestAction":null}],"agingCount":11}

-> 200, as expected
-> latestAction is the action just logged

== Logging an action on a vehicle that is not aging is rejected
$ curl -X POST http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles/e7d1a9b3-2c4f-4e8a-9b5d-6f1c3a7e2d40/actions -H Content-Type: application/json -d {"actionType":"HOLD","createdBy":"Demo Manager"}
{"error":{"code":"VEHICLE_NOT_AGING","message":"Actions can only be logged on vehicles in stock for more than 90 days."}}

-> 422, as expected

== A malformed vehicle ID is not found
$ curl -X POST http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles/not-a-uuid/actions -H Content-Type: application/json -d {"actionType":"HOLD","createdBy":"Demo Manager"}
{"error":{"code":"NOT_FOUND","message":"The dealership or vehicle was not found."}}

-> 404, as expected

== An invalid body is rejected with field errors
$ curl -X POST http://localhost:8080/api/v1/dealerships/3f6c1e2a-8b4d-4c7e-9f1a-2d5b6c7e8f90/vehicles/5c8e2f14-7a3b-4d9e-b1c6-0f2a4e6d8b13/actions -H Content-Type: application/json -d {"actionType":"DISCOUNT","createdBy":""}
{"error":{"code":"INVALID_REQUEST","message":"The request is invalid.","fields":{"actionType":"must be one of PRICE_REDUCTION_PLANNED, TRANSFER_TO_ANOTHER_LOT, SEND_TO_AUCTION, MARKETING_PROMOTION, HOLD, OTHER","createdBy":"is required"}}}

-> 400, as expected

All 15 checks passed

```

</details>
