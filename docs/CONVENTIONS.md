<!-- docs/CONVENTIONS.md -->
<!-- Header, naming, commit and branch conventions of dsrnet-sentinel. -->
<!-- For all contributors; see also rules.md for design rules. -->

# Conventions

## File header

Every file starts with three comment lines:

1. The path of the file from the repository root.
2. What the file does (and which commands it contains, if any).
3. Who uses it and which other modules it depends on.

Exceptions: empty placeholders (`.gitkeep`) and `LICENSE`. In shell scripts the
shebang comes first and the header occupies lines 2 to 4.

`scripts/check_headers.sh` enforces this rule under `modules/` and `pkg/`.

### Go

```go
// modules/netdev/reader.go
// Reads per-interface counters from the kernel.
// Used by the daemon; depends on modules/domain and modules/platform.
```

### SQL

```sql
-- modules/store/schema.sql
-- Creates the metrics and events tables.
-- Used by modules/store only; depends on nothing.
```

### TOML

```toml
# modules/config/default.toml
# Default settings shipped with the binaries.
# Read by modules/config; users override it in their XDG config directory.
```

### YAML

```yaml
# modules/alerts/testdata/rules.yaml
# Sample alert rules for tests.
# Used by the tests of modules/alerts.
```

### Shell

```bash
#!/usr/bin/env bash
# scripts/check_headers.sh
# Verifies the 3-line header of source files.
# Usable by developers and CI; needs only bash and find.
```

### Markdown

```markdown
<!-- docs/CONVENTIONS.md -->
<!-- Header, naming, commit and branch conventions. -->
<!-- For all contributors. -->
```

## Naming

| Item         | Name                                   |
|--------------|----------------------------------------|
| Module path  | `github.com/dansrubio/dsrnet-sentinel` |
| CLI binary   | `sentinel`                             |
| Daemon       | `sentineld`                            |
| GUI binary   | `dsrnet-sentinel-app` (optional, Linux, CGO isolated in `modules/app`) |
| Package name | `dsrnet-sentinel`                      |

### XDG paths

| Purpose | Path (default when the variable is unset)                     |
|---------|---------------------------------------------------------------|
| Config  | `$XDG_CONFIG_HOME/dsrnet-sentinel/` (`~/.config/...`)         |
| Data    | `$XDG_DATA_HOME/dsrnet-sentinel/` (`~/.local/share/...`)      |
| State   | `$XDG_STATE_HOME/dsrnet-sentinel/` (`~/.local/state/...`)     |
| Cache   | `$XDG_CACHE_HOME/dsrnet-sentinel/` (`~/.cache/...`)           |
| Runtime | `$XDG_RUNTIME_DIR/dsrnet-sentinel/` (no default)              |

## Commits

[Conventional Commits](https://www.conventionalcommits.org/): `type(scope): summary`.

Types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, `perf`.

Examples:

- `feat(netdev): read interface counters`
- `fix(store): close rows after query`
- `docs(readme): describe build steps`
- `perf(probe): reuse the ICMP socket`

## Branches

- `feature/<short-name>`, for example `feature/netdev-reader`.
- `fix/<short-name>`, for example `fix/dns-timeout`.
