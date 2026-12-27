# SPDX-FileCopyrightText: 2026 Thomas Vincent <thomasvincent@gmail.com>
# SPDX-License-Identifier: Apache-2.0

.PHONY: build test coverage vuln lint clean install fmt vet all package

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "unknown")
# Select these before make resolves the shared build prerequisite.
# With "make all package", build can run before package is visited.
ifneq ($(filter package,$(MAKECMDGOALS)),)
build: BUILD_FLAGS = -trimpath
ifndef DATE
build: DATE = $(shell TZ=UTC git -c log.showSignature=false log -1 --format=%cd --date=format-local:%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u +"%Y-%m-%dT%H:%M:%SZ")
endif
endif
GOVULNCHECK_VERSION ?= v1.11.0
DATE    ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS  = -ldflags "-X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.buildDate=$(DATE)"

build:
	go build $(BUILD_FLAGS) $(LDFLAGS) -o bin/ranclean ./cmd/ranclean

package: build
	mkdir -p dist
	go run ./internal/pack > dist/ranclean.tar.gz
	cd dist && shasum -a 256 ranclean.tar.gz > SHA256SUMS && shasum -a 256 -c SHA256SUMS
	@set -eu; \
	dir=$$(mktemp -d); \
	trap 'rm -rf "$$dir"' EXIT; \
	tar -xzf dist/ranclean.tar.gz -C "$$dir"; \
	cd "$$dir"; \
	./ranclean version; \
	./ranclean doctor --config examples/.ranclean.yaml; \
	./ranclean run --config examples/.ranclean.yaml --jobs 1; \
	test "$$(cat .ranclean/out/lint.1.log)" = lint; \
	test "$$(cat .ranclean/out/test.1.log)" = test

install:
	go install $(LDFLAGS) ./cmd/ranclean

test:
	go test -race -count=1 ./...

# Fails unless the tests run every statement, and lists the ones they missed.
coverage:
	go test -race -count=1 -coverprofile=coverage.out ./...
	@awk 'NR > 1 && $$(NF-1) > 0 { blocks++ } NR > 1 && $$(NF-1) > 0 && $$NF == 0 { print "not covered: " $$1; missed = 1 } \
		END { if (!blocks) { print "no coverage data"; exit 1 } exit missed }' coverage.out

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

lint:
	golangci-lint run ./...

clean:
	rm -rf bin/ .ranclean/out/

fmt:
	gofmt -w .
	goimports -w .

vet:
	go vet ./...

all: lint coverage build
