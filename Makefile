# One command runs every test: make test (CLAUDE.md §3, docs/06-process/tdd.md).
.PHONY: test test-go test-web test-docs test-gateway build release release-windows validation-record test-db-stop demo demo-stop acceptance load-test

test: test-go test-web test-docs

# Starts the throwaway test PostgreSQL (tools/test-db.sh) and runs every Go test against it.
test-go:
	url=$$(tools/test-db.sh start) && bin=$$(tools/test-db.sh bin) && cd server && go vet ./... && PATH="$$bin:$$PATH" CMS_TEST_DB_URL="$$url" go test -count=1 -timeout 60m ./...

# The deployment test of the access gateway (FR-GW-01): needs root and sshd; see the head of the script.
test-gateway:
	tools/gateway-test.sh

# The documents agree with each other, and the check of them still finds an over-claim.
test-docs:
	python3 tools/check_gaps.py
	python3 tools/check_gaps_test.py
	python3 tools/validation_record_test.py

test-web: web/node_modules
	cd web && npm test

build: web/node_modules
	cd server && go build ./...
	cd web && npm run build

# The files to carry to the servers, in dist/. cms-signer needs cgo; build it for
# Windows as the installation guide says. `go version -m` shows the commit.
release: web/node_modules
	@# A release is made of a commit: a change that is in no commit would be built in, and nobody could say what.
	@changes=$$(git status --porcelain) && test -z "$$changes" || { echo "release: stopped: there are changes that are in no commit:"; git status --porcelain; exit 1; }
	rm -rf dist && mkdir dist
	cd server && CGO_ENABLED=0 go build -trimpath -buildvcs=true -o ../dist/ ./cmd/cms-server ./cmd/cms-auditor ./cmd/cms-verify
	cd server && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=true -o ../dist/ ./cmd/cms-verify
	cd server && CGO_ENABLED=1 go build -trimpath -buildvcs=true -o ../dist/ ./cmd/cms-signer
	cd web && npm run build && cp -r dist ../dist/web && cp -r dist-auditor ../dist/web-auditor
	cp -r deploy/systemd dist/systemd
	cp -r deploy/gateway dist/gateway
	cp -r deploy/firewall dist/firewall
	git describe --tags --always --dirty > dist/VERSION
	cd dist && find . -type f ! -name SHA256SUMS | sort | xargs sha256sum > SHA256SUMS

# The release with the folder that is carried to the officers' Windows computers (F10.8, ADR-053): the signing
# program, the set-up program and the list of their fingerprints. Needs MinGW-w64 for the signing program.
release-windows: release
	mkdir dist/windows
	cd server && GOOS=windows GOARCH=amd64 CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc go build -trimpath -buildvcs=true -o ../dist/windows/ ./cmd/cms-signer
	cd server && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -buildvcs=true -o ../dist/windows/ ./cmd/cms-setup
	cd dist/windows && sha256sum cms-setup.exe cms-signer.exe > SHA256SUMS
	cd dist && find . -type f ! -name SHA256SUMS | sort | xargs sha256sum > SHA256SUMS

# The validation record of this system (FR-LAB-07, ADR-039): builds the release, runs every test on this commit
# and writes validation/<commit>/validation-record.html, which is printed and signed. Ends with an error, after
# writing the record, when a test did not pass.
validation-record: release web/node_modules
	cd web && npm run build
	url=$$(tools/test-db.sh start) && bin=$$(tools/test-db.sh bin) && PATH="$$bin:$$PATH" CMS_TEST_DB_URL="$$url" python3 tools/validation_record.py run validation/$$(git rev-parse --short=12 HEAD)
	python3 tools/validation_record.py record validation/$$(git rev-parse --short=12 HEAD)

web/node_modules: web/package-lock.json
	cd web && npm ci --no-audit --no-fund
	touch web/node_modules

test-db-stop:
	tools/test-db.sh stop

# The demo on one computer: its own database and servers with made-up officers and cases (walkthrough M10 F10.9).
demo: web/node_modules
	cd web && npm run build
	cd server && go run ./internal/demo start -web ../web/dist -web-auditor ../web/dist-auditor

demo-stop:
	cd server && go run ./internal/demo stop

# The two runs with which the finished system is accepted; neither is part of "make test". Both start the built
# programs as the demo does, on its addresses (stop a demo first), and remove everything at the end. The lines
# are written to validation/<commit>/ too.
# The acceptance run: the thirteen steps of docs/05-delivery/mvp.md §3. About ten minutes, five of them waiting.
acceptance: web/node_modules
	cd web && npm run build
	cd server && CMS_ACCEPTANCE_OUT="$(CURDIR)/validation/$$(git rev-parse --short=12 HEAD)/acceptance.txt" go test -tags acceptance -run TestAcceptance -count=1 -timeout 30m -v ./internal/demo

# The load test of NFR-PERF-01: 50 officers at once. LOAD_CASES and the other settings are at the head of
# server/internal/demo/load_test.go. Run it on a machine that does nothing else.
load-test: web/node_modules
	cd web && npm run build
	cd server && LOAD_OUT="$(CURDIR)/validation/$$(git rev-parse --short=12 HEAD)/load-test.txt" go test -tags loadtest -run TestLoad -count=1 -timeout 120m -v ./internal/demo
