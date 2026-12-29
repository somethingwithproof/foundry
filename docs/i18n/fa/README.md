> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![مجوز](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

یک اجراکننده CI مبتنی بر پروفایل که پیکربندی YAML را به یک برنامه اجرایی مرتب‌شده بر اساس وابستگی تبدیل می‌کند. همان ابزار خط فرمان `ranclean` می‌تواند برنامه را بررسی کرده و دستورها را به‌صورت محلی یا در یک کار CI اجرا کند.

## طراحی

- پیکربندی (`internal/config/config.go`) پروفایل‌ها، مراحل، وابستگی‌ها، متغیرهای محیطی، زمان‌های انتظار و تلاش‌های مجدد را تعریف می‌کند.
- برنامه‌ریزی (`internal/plan`) ترتیب وابستگی‌ها را اعتبارسنجی کرده و برنامه اجرایی را تولید می‌کند.
- اجرا (`internal/exec`) مراحل را با هم‌زمانی محدود اجرا کرده و لاگ‌ها و نتایج را ثبت می‌کند.

## شروع سریع

نسخه Go 1.27.5 یا جدیدتر در `go.mod` تعریف شده است. از همین مخزن:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

فایل `.ranclean.yaml` را بسازید:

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

ابزار خط فرمان را اجرا کنید:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## رابط خط فرمان (CLI)

| دستور | گزینه‌ها |
| --- | --- |
| `doctor` | `--config`، `--lang` |
| `plan` | `--config`، `--profile`، `--json`، `--lang` |
| `run` | `--config`، `--profile`، `--jobs`، `--keep-going`، `--step`، `--no-deps`، `--json`، `--lang` |
| `version` | `--json`، `--lang` |

## بومی‌سازی

`ranclean` ترجمه‌های ۴۵ زبان محلی (۲۰ زبان رده اول، ۱۵ زبان آفریقایی و ۱۰ زبان آسیایی) را در خود جای داده است. انتخاب زبان از `LC_ALL`، `LC_MESSAGES` و `LANG` پیروی می‌کند و با `--lang` قابل بازنویسی است:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## توسعه

```bash
make build
make test
make lint
make vet
```

## مجوز

[Apache License 2.0](../../../LICENSE).
