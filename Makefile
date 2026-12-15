# One command runs every test: make test (CLAUDE.md §3, docs/06-process/tdd.md).
.PHONY: test test-go test-web build test-db-stop

test: test-go test-web

# Starts the throwaway test PostgreSQL (tools/test-db.sh) and runs every Go test against it.
test-go:
	url=$$(tools/test-db.sh start) && cd server && go vet ./... && CMS_TEST_DB_URL="$$url" go test -count=1 ./...

test-web: web/node_modules
	cd web && npm test

build: web/node_modules
	cd server && go build ./...
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci --no-audit --no-fund
	touch web/node_modules

test-db-stop:
	tools/test-db.sh stop
