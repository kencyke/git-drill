# golangci-lint comes from the devcontainer; its version is set in
# .devcontainer/devcontainer.json and, for CI, in .github/workflows/ci.yml.
GOVULNCHECK_VERSION := v1.11.0

# VERSION stamps the binary, e.g. `make build VERSION=v1.2.3`. Without it the
# binary reports the version Go derives from the module or the checkout.
VERSION ?=
LDFLAGS := $(if $(VERSION),-ldflags "-X github.com/kencyke/git-drill/internal/buildinfo.version=$(VERSION)")

.PHONY: build test lint fmt vuln check clean

build:
	go build $(LDFLAGS) -o build/bin/git-drill .

test:
	go test -race ./...

lint:
	golangci-lint run
	go mod tidy -diff

fmt:
	golangci-lint fmt

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

check: lint test vuln

clean:
	rm -rf build dist
