> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Ліцензія](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Інструмент запуску CI на основі профілів, який перетворює конфігурацію YAML на план виконання, впорядкований за залежностями. Той самий інтерфейс командного рядка `ranclean` дозволяє перевіряти план і виконувати команди локально або всередині завдання CI.

## Архітектура

- Конфігурація (`internal/config/config.go`) визначає профілі, кроки, залежності, змінні середовища, тайм-аути та повторні спроби.
- Планування (`internal/plan`) перевіряє порядок залежностей і формує план виконання.
- Виконання (`internal/exec`) запускає кроки з обмеженою паралельністю та записує журнали й результати.

## Швидкий старт

У `go.mod` оголошено Go 1.27.5 або новішу версію. Із цієї локальної копії:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Створіть `.ranclean.yaml`:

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

Запустіть CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Команда | Параметри |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Локалізація

`ranclean` містить вбудовані переклади для 45 локалей (20 рівня Tier 1, 15 африканських і 10 азійських локалей). Вибір локалі враховує `LC_ALL`, `LC_MESSAGES` та `LANG` і може бути перевизначений за допомогою `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Розробка

```bash
make build
make test
make lint
make vet
```

## Ліцензія

[Apache License 2.0](../../../LICENSE).
