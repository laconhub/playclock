GO ?= go
GOLANGCI_LINT ?= golangci-lint

.PHONY: help test coverage benchmark lint lint-fix fmt tidy audit check clean

## help: Show this help message
help:
	@echo "Usage: make [target]"
	@sed -n 's/^##//p' $(MAKEFILE_LIST) | column -t -s ':' | sed -e 's/^/ /'

## test: Run tests with race detection
test:
	$(GO) test -race -shuffle=on -coverprofile=coverage.out -coverpkg=. .

## coverage: Generate an HTML coverage report
coverage: test
	$(GO) tool cover -html=coverage.out -o coverage.html
	@echo "report written to coverage.html"

## benchmark: Run benchmarks
benchmark:
	$(GO) test -run=NONE -bench=. -benchmem ./...

## lint: Run golangci-lint
lint:
	$(GOLANGCI_LINT) run ./...

## lint-fix: Run golangci-lint with auto-fix
lint-fix:
	$(GOLANGCI_LINT) run --fix ./...

## fmt: Format code and run go vet
fmt:
	$(GO) fmt ./...
	$(GO) vet ./...

## tidy: Tidy go.mod and verify it is unchanged
tidy:
	$(GO) mod tidy
	git diff --exit-code go.mod

## audit: Scan dependencies for known vulnerabilities
audit:
	$(GO) run golang.org/x/vuln/cmd/govulncheck@latest ./...

## check: Run everything CI runs
check: fmt lint test

## clean: Remove coverage artifacts
clean:
	rm -f coverage.out coverage.html
	$(GO) clean -testcache
