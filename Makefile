# Makefile
# Build, test and check targets for dsrnet-sentinel.
# On Windows (use Git Bash) the binaries get the .exe suffix.

GOOS ?= $(shell go env GOOS)

ifeq ($(GOOS),windows)
EXT := .exe
else
EXT :=
endif

.PHONY: build test vet lint headers run-daemon run-cli report devices geo tui clean install uninstall install-systemd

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

run-daemon: build
	./dist/sentineld --foreground --config docs/example-config.toml

run-cli: build
	./dist/sentinel$(EXT) --help

report: build
	./dist/sentinel$(EXT) report --output markdown

devices: build
	./dist/sentinel$(EXT) devices --format table

geo: build
	./dist/sentinel$(EXT) geo --format table

tui: build
	./dist/sentinel$(EXT) tui

clean:
	rm -rf dist/

# Installs both binaries in ~/.local/bin; no root needed. The systemd unit is
# managed apart, with "sentinel daemon install".
install: build
	install -Dm755 dist/sentinel$(EXT) $(HOME)/.local/bin/sentinel$(EXT)
	install -Dm755 dist/sentineld$(EXT) $(HOME)/.local/bin/sentineld$(EXT)
	@case ":$$PATH:" in \
	  *":$(HOME)/.local/bin:"*) ;; \
	  *) echo "warning: $(HOME)/.local/bin is not in PATH" ;; \
	esac
	@echo "Installed to $(HOME)/.local/bin. Ensure that directory is in PATH."

uninstall:
	rm -f $(HOME)/.local/bin/sentinel$(EXT) $(HOME)/.local/bin/sentineld$(EXT)
	@echo "Removed binaries. Run 'sentinel daemon uninstall' separately to remove the unit."

# Optional alternative to "sentinel daemon install": copies the reference unit
# and points ExecStart at the binary that "make install" put in ~/.local/bin.
install-systemd:
	mkdir -p $(HOME)/.config/systemd/user
	sed 's|^ExecStart=/usr/bin/sentineld|ExecStart=$(HOME)/.local/bin/sentineld|' \
	  docs/systemd/sentineld.service > $(HOME)/.config/systemd/user/sentineld.service
	@echo "Unit written. Run: systemctl --user daemon-reload && systemctl --user enable --now sentineld.service"
