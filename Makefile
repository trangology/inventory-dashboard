BASE_URL ?= http://localhost:8080

.PHONY: test test-local demo lint check-deps

## test: run all tests in a container against the Compose database (needs only Docker)
test:
	docker compose run --rm test

## test-local: run all tests with a local Go toolchain; set TEST_DATABASE_URL for the end-to-end tests
test-local:
	go test -race -count=1 ./...

## demo: walk the main workflow with curl against a running service and check each status code
demo:
	BASE_URL=$(BASE_URL) ./scripts/demo.sh

## lint: formatting, vet and the dependency rule
lint: check-deps
	@test -z "$$(gofmt -l .)" || (echo "gofmt needed:"; gofmt -l .; exit 1)
	go vet ./...

## check-deps: the domain must not depend on adapters, the database driver or HTTP
check-deps:
	@if go list -deps ./internal/domain/... | grep -E 'internal/adapter|jackc/pgx|pressly/goose|^net/http$$'; then \
		echo "internal/domain imports an adapter or infrastructure package"; exit 1; \
	else echo "dependency rule OK: internal/domain imports no adapter, pgx, goose or net/http"; fi
