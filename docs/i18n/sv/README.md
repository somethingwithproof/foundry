> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Licens](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

En profilbaserad CI-runner som omvandlar en YAML-konfiguration till en beroendeordnad exekveringsplan. Samma `ranclean`-CLI kan inspektera planen och köra kommandon lokalt eller i ett CI-jobb.

## Design

- Konfiguration (`internal/config/config.go`) definierar profiler, steg, beroenden, miljövariabler, tidsgränser och omförsök.
- Planering (`internal/plan`) validerar beroendeordningen och skapar exekveringsplanen.
- Exekvering (`internal/exec`) kör steg med begränsad samtidighet och registrerar loggar och resultat.

## Snabbstart

Go 1.27.5 eller senare anges i `go.mod`. Från denna utcheckning:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Skapa `.ranclean.yaml`:

```yaml
version: 1
project:
  name: example
profiles:
  default:
    steps:
      - id: inspect
        type: shell
        command: ["go", "version"]
      - id: test
        type: shell
        deps: ["inspect"]
        command: ["go", "test", "./..."]
```

Kör CLI-verktyget:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Kommando | Alternativ |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Lokalisering

`ranclean` bäddar in översättningar för 45 språkområden (20 Tier 1-, 15 afrikanska och 10 asiatiska språkområden). Språkvalet följer `LC_ALL`, `LC_MESSAGES` och `LANG` och kan åsidosättas med `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Utveckling

```bash
make build
make test
make lint
make vet
```

## Licens

[Apache License 2.0](../../../LICENSE).
