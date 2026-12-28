GO_TOOL = go tool -modfile=tools/go.mod

.PHONY: check check-go check-web audit audit-go audit-web limits mockup install images check-containers

check: check-go check-web limits audit

check-go:
	go vet -tags containers ./...
	$(GO_TOOL) golangci-lint run ./...
	go test -race ./...

check-web:
	cd web && npm run lint && npm run typecheck && npm test

# Proves that the 20-line limit is really enforced in both languages.
limits:
	sh scripts/check-function-limit.sh

audit: audit-go audit-web

audit-go:
	$(GO_TOOL) govulncheck ./...

audit-web:
	cd web && npm audit

mockup:
	cd web && npm run build:mockup

install:
	cd web && npm ci

images:
	docker build --tag shellhatch-shellbox:test shellbox

# Needs Docker and the images. Everything else runs without Docker.
check-containers:
	go test -tags containers -count=1 -timeout 2m ./test/...
