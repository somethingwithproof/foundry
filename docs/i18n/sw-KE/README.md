> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Mtekelezaji wa CI unaotumia wasifu ambao hugeuza usanidi wa YAML kuwa mpango wa utekelezaji uliopangwa kulingana na utegemezi. CLI hiyo hiyo ya `ranclean` inaweza kukagua mpango huo na kutekeleza amri ndani ya mashine au ndani ya kazi ya CI.

## Muundo

- Usanidi (`internal/config/config.go`) hufafanua wasifu, hatua, utegemezi, vigezo vya mazingira, muda wa kuisha, na majaribio ya kurudia.
- Upangaji (`internal/plan`) huthibitisha mpangilio wa utegemezi na kuunda mpango wa utekelezaji.
- Utekelezaji (`internal/exec`) huendesha hatua kwa usambamba uliodhibitiwa na kurekodi kumbukumbu na matokeo.

## Mwanzo wa haraka

Go 1.27.5 au toleo jipya zaidi limebainishwa katika `go.mod`. Kutoka kwenye nakala hii:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Unda `.ranclean.yaml`:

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

Endesha CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Amri | Chaguo |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Ujanibishaji

`ranclean` hujumuisha tafsiri za lugha na maeneo 45 (maeneo 20 ya Daraja la 1, 15 ya Afrika, na 10 ya Asia). Uteuzi wa eneo huheshimu `LC_ALL`, `LC_MESSAGES`, na `LANG` na unaweza kubatilishwa kwa kutumia `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Uendelezaji

```bash
make build
make test
make lint
make vet
```

## Leseni

[Leseni ya Apache 2.0](../../../LICENSE).
