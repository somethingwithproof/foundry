# CLAUDE.md

Profile-based CI/CD engine with DAG execution model. CLI binary: `anvil`.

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
- Configuration in `.foundry.yaml` (YAML profiles with step dependencies)
- Output artifacts written to `.foundry/out/` directory
- Step types: shell, plugin, script
- Commands: `anvil doctor`, `anvil plan`, `anvil run`
