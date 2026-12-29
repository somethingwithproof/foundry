> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Lisensie](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

'n Profielgebaseerde CI-uitvoerder wat 'n YAML-konfigurasie in 'n afhanklikheidsgeordende uitvoeringsplan omskakel. Dieselfde `ranclean`-CLI kan die plan inspekteer en opdragte plaaslik of binne 'n CI-taak uitvoer.

## Ontwerp

- Konfigurasie (`internal/config/config.go`) definieer profiele, stappe, afhanklikhede, omgewingsveranderlikes, tydsbeperkings en herpogings.
- Beplanning (`internal/plan`) valideer afhanklikheidsordening en lewer die uitvoeringsplan.
- Uitvoering (`internal/exec`) voer stappe met begrensde gelyktydigheid uit en teken logs en resultate aan.

## Vinnige begin

Go 1.27.5 of nuwer word in `go.mod` verklaar. Vanuit hierdie werkkopie:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Skep `.ranclean.yaml`:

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

Voer die CLI uit:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Opdrag | Opsies |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Lokalisering

`ranclean` sluit vertalings vir 45 locales (20 Vlak 1-, 15 Afrika- en 10 Asiatiese locales) in. Locale-keuse respekteer `LC_ALL`, `LC_MESSAGES` en `LANG` en kan met `--lang` oorheers word:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Ontwikkeling

```bash
make build
make test
make lint
make vet
```

## Lisensie

[Apache License 2.0](../../../LICENSE).
