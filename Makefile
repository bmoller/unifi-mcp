GO ?= go
GOLANGCI_LINT ?= golangci-lint
GOVULNCHECK ?= govulncheck
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION := v1.10.0
COVERAGE_MIN := 90

.PHONY: build test cover lint vuln probe live tools check

build:
	$(GO) build -trimpath -o bin/unifi-mcp ./cmd/unifi-mcp

test:
	$(GO) test -race ./...

cover:
	$(GO) test -race -covermode=atomic \
		-coverpkg=$$($(GO) list ./... | grep -v /internal/testutil/ | paste -sd, -) \
		-coverprofile=coverage.out ./...
	@total=$$($(GO) tool cover -func=coverage.out | awk '/^total:/ {sub("%", "", $$3); print $$3}'); \
	echo "total coverage: $$total%"; \
	awk -v t="$$total" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(t + 0 >= m + 0) }' \
		|| { echo "coverage is below $(COVERAGE_MIN)%"; exit 1; }

lint:
	$(GOLANGCI_LINT) run --build-tags live,probe ./...

vuln:
	$(GOVULNCHECK) ./...

# Sends GET requests to the configured controller; run on a host that can reach it.
probe:
	$(GO) test -tags probe -run TestProbe -count=1 -v ./internal/unifi/

# Sends GET requests to the configured controller; run on a host that can reach it.
live:
	UNIFI_MCP_LIVE=1 $(GO) test -tags live -run TestLive -count=1 -v ./internal/unifi/

tools:
	$(GO) install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	$(GO) install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

check: lint cover vuln
