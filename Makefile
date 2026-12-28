GO_TOOL = go tool -modfile=tools/go.mod

.PHONY: check check-go check-web audit audit-go audit-web limits pins mockup install web images check-containers check-browser

check: check-go check-web limits pins audit

check-go:
	go vet -tags containers ./...
	$(GO_TOOL) golangci-lint run ./...
	go test -race ./...

check-web:
	cd web && npm run lint && npm run typecheck && npm test

# Proves that the 20-line limit is really enforced in both languages.
limits:
	sh scripts/check-function-limit.sh

# Refuses images and CI actions that somebody else could change, and promises
# in the threat model that no test keeps.
pins:
	sh scripts/check-pins.sh
	sh scripts/check-test-ids.sh

audit: audit-go audit-web

audit-go:
	$(GO_TOOL) govulncheck ./...

audit-web:
	cd web && npm audit

mockup:
	cd web && npm run build:mockup

# Fills the folder that the Go program embeds.
web:
	cd web && npm run build

install:
	cd web && npm ci

images:
	docker build --tag shellhatch-shellbox:test shellbox
	docker build --tag shellhatch:test .

# Needs Docker and the images. Everything else runs without Docker.
check-containers:
	go test -tags containers -count=1 -timeout 2m -p 1 ./test/shellbox ./test/compose

# Also needs the Node.js packages and Chromium.
check-browser: web
	go test -tags containers -count=1 -timeout 5m ./test/browser
