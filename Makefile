BINARY := restorelab
PKG    := github.com/techdev-lab/restorelab
CMD    := ./cmd/restorelab

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

.PHONY: all build test vet fmt fmt-check lint clean install run validate

all: fmt-check vet test build

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) $(CMD)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@out=$$(gofmt -l cmd internal); \
	if [ -n "$$out" ]; then echo "not formatted:"; echo "$$out"; exit 1; fi
	@echo "gofmt: OK"

lint: vet fmt-check

clean:
	rm -f $(BINARY)
	rm -f report.json report.html

install:
	go install -ldflags "$(LDFLAGS)" $(CMD)

run: build
	./$(BINARY) run examples/postgres-restic.yaml

validate: build
	./$(BINARY) validate examples/postgres-restic.yaml
