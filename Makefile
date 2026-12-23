# golangci-lint comes from the devcontainer; its version is set in
# .devcontainer/devcontainer.json and, for CI, in .github/workflows/ci.yml.
GOVULNCHECK_VERSION := v1.11.0
# Keep in step with the goreleaser version in .github/workflows/*.yml.
GORELEASER_VERSION := v2.20.7
# CI installs a goreleaser binary and passes GORELEASER=goreleaser.
GORELEASER ?= go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION)

# VERSION stamps the binary, e.g. `make build VERSION=v1.2.3`. Without it the
# binary reports the version Go derives from the module or the checkout.
VERSION ?=
LDFLAGS := $(if $(VERSION),-ldflags "-X github.com/kencyke/git-drill/internal/buildinfo.version=$(VERSION)")

.PHONY: build test lint fmt vuln check assets snapshot snapshot-test clean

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

# The files that ship next to the binary in a release archive. They are
# printed by the binary, so they always describe the commands it has.
assets: build
	mkdir -p build/man/man1 build/completions
	build/bin/git-drill man > build/man/man1/git-drill.1
	build/bin/git-drill completion bash > build/completions/git-drill.bash
	build/bin/git-drill completion zsh > build/completions/git-drill.zsh
	build/bin/git-drill completion fish > build/completions/git-drill.fish

# Builds the release archives into dist/ without publishing anything.
snapshot:
	$(GORELEASER) release --snapshot --clean

# Checks the archive from `make snapshot` and installs from it with scripts/install.sh.
snapshot-test:
	scripts/test-install.sh dist

clean:
	rm -rf build dist
