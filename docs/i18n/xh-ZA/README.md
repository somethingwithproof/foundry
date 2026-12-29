> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Ilayisensi](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Umkhupheli we-CI osekelwe kwiprofayile oguqula ubumbeko lwe-YAML lube sisicwangciso sokuqhuba esilandelelaniswe ngokuxhomekeka. Kwangale `ranclean` CLI inye inokuhlola isicwangciso kwaye iqhube imiyalelo kwikhompyutha yakho okanye ngaphakathi komsebenzi we-CI.

## Uyilo

- Ubumbeko (`internal/config/config.go`) luchaza iiprofayile, amanyathelo, ukuxhomekeka, izinto eziguquguqukayo zemo engqongileyo, ixesha lokuphela, kunye nokuzama kwakhona.
- Ukucwangcisa (`internal/plan`) kuqinisekisa ulandelelwano lokuxhomekeka kwaye kuvelise isicwangciso sokuqhuba.
- Ukuqhuba (`internal/exec`) kuqhuba amanyathelo ngokusebenzisa ngaxeshanye okulinganiselweyo kwaye kurekhoda iilogi kunye neziphumo.

## Ukuqala ngokukhawuleza

I-Go 1.27.5 okanye entsha ibhengezwe kwi-`go.mod`. Ukusuka kule khopi ilayishiweyo:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Yenza i-`.ranclean.yaml`:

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

Qhuba i-CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Umyalelo | Iinketho |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Ulungiselelo lweelwimi

I-`ranclean` ifakela iinguqulelo zeelwimi zasekuhlaleni ezingama-45 (ezingama-20 ze-Tier 1, ezili-15 zase-Afrika, nezili-10 zase-Asia). Ukukhethwa kolwimi lwasekuhlaleni kuhlonipha i-`LC_ALL`, `LC_MESSAGES`, ne-`LANG` kwaye kunokubekwa ecaleni nge-`--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Uphuhliso

```bash
make build
make test
make lint
make vet
```

## Ilayisensi

[Apache License 2.0](../../../LICENSE).
