# Makefile
# Build, test and check targets for dsrnet-sentinel.
# On Windows (use Git Bash) the binaries get the .exe suffix.

GOOS ?= $(shell go env GOOS)

ifeq ($(GOOS),windows)
EXT := .exe
else
EXT :=
endif

.PHONY: build test vet lint headers clean

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/sentinel$(EXT) ./modules/cmd/sentinel
	CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/sentineld$(EXT) ./modules/cmd/sentineld

# The race detector needs CGO and a C compiler.
test:
	go test -race ./...

vet:
	go vet ./...

lint:
	golangci-lint run

headers:
	./scripts/check_headers.sh

clean:
	rm -rf dist/
