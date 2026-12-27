> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Lizenz](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Ein profilbasierter CI-Runner, der eine YAML-Konfiguration in einen nach Abhängigkeiten geordneten Ausführungsplan umwandelt. Dieselbe `ranclean`-CLI kann den Plan prüfen und Befehle lokal oder in einem CI-Job ausführen.

## Aufbau

- Konfiguration (`internal/config/config.go`) definiert Profile, Schritte, Abhängigkeiten, Umgebungsvariablen, Timeouts und Wiederholungsversuche.
- Planung (`internal/plan`) validiert die Abhängigkeitsreihenfolge und erstellt den Ausführungsplan.
- Ausführung (`internal/exec`) führt Schritte mit begrenzter Parallelität aus und zeichnet Protokolle sowie Ergebnisse auf.

## Schnellstart

In `go.mod` ist Go 1.27.5 oder neuer festgelegt. Aus diesem Checkout:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

`.ranclean.yaml` erstellen:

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

CLI ausführen:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Befehl | Optionen |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Lokalisierung

`ranclean` bettet Übersetzungen für 45 Locales (20 Tier-1-, 15 afrikanische und 10 asiatische Locales) ein. Die Locale-Auswahl berücksichtigt `LC_ALL`, `LC_MESSAGES` und `LANG` und lässt sich mit `--lang` überschreiben:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Entwicklung

```bash
make build
make test
make lint
make vet
```

## Lizenz

[Apache License 2.0](../../../LICENSE).
