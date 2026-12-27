# CLAUDE.md

Runs a project's checks and proves which code they covered. CLI binary: `ranclean`.

## Stack
- Go 1.27.5

## Build & Test
```bash
make build
make coverage   # race-enabled tests; fails on any uncovered statement
golangci-lint run ./...
make vuln
```

## Notes
- Configuration in `.ranclean.yaml` (YAML profiles with step dependencies)
- Output artifacts written to `.ranclean/out/` directory
- Step types: shell
- Commands: `ranclean doctor`, `ranclean plan`, `ranclean run`, `ranclean verify`
- Before saying a change is done, run `ranclean run` and `ranclean verify`
