> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Licencia](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Un ejecutor de CI basado en perfiles que convierte una configuración YAML en un plan de ejecución ordenado por dependencias. La misma CLI `ranclean` permite inspeccionar el plan y ejecutar comandos de forma local o dentro de un trabajo de CI.

## Diseño

- La configuración (`internal/config/config.go`) define perfiles, pasos, dependencias, variables de entorno, tiempos de espera y reintentos.
- La planificación (`internal/plan`) valida el orden de las dependencias y genera el plan de ejecución.
- La ejecución (`internal/exec`) ejecuta los pasos con concurrencia acotada y registra los registros y resultados.

## Inicio rápido

En `go.mod` se declara Go 1.27.5 o superior. Desde esta copia de trabajo:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Crea `.ranclean.yaml`:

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

Ejecuta la CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Comando | Opciones |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Localización

`ranclean` integra traducciones para 45 configuraciones regionales (20 de nivel 1, 15 africanas y 10 asiáticas). La selección de configuración regional respeta `LC_ALL`, `LC_MESSAGES` y `LANG`, y se puede anular con `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Desarrollo

```bash
make build
make test
make lint
make vet
```

## Licencia

[Licencia Apache 2.0](../../../LICENSE).
