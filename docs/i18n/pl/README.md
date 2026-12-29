> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Licencja](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Oparty na profilach runner CI, który przekształca konfigurację YAML w plan wykonania uporządkowany według zależności. To samo narzędzie CLI `ranclean` może analizować plan i wykonywać polecenia lokalnie lub w ramach zadania CI.

## Architektura

- Konfiguracja (`internal/config/config.go`) definiuje profile, kroki, zależności, zmienne środowiskowe, limity czasu i ponowne próby.
- Planowanie (`internal/plan`) weryfikuje kolejność zależności i generuje plan wykonania.
- Wykonywanie (`internal/exec`) uruchamia kroki z ograniczoną współbieżnością oraz rejestruje logi i wyniki.

## Szybki start

W pliku `go.mod` zadeklarowano wersję Go 1.27.5 lub nowszą. W katalogu roboczym repozytorium:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Utwórz plik `.ranclean.yaml`:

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

Uruchom CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Polecenie | Opcje |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Lokalizacja

Narzędzie `ranclean` zawiera wbudowane tłumaczenia dla 45 ustawień regionalnych (20 z grupy Tier 1, 15 afrykańskich i 10 azjatyckich). Wybór języka uwzględnia zmienne `LC_ALL`, `LC_MESSAGES` i `LANG` oraz można go nadpisać flagą `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Rozwój

```bash
make build
make test
make lint
make vet
```

## Licencja

[Apache License 2.0](../../../LICENSE).
