> [English](../../../README.md)

# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](../../../LICENSE)

Trình chạy CI dựa trên profile giúp chuyển đổi tệp cấu hình YAML thành kế hoạch thực thi được sắp xếp theo thứ tự phụ thuộc. Chính CLI `ranclean` này có thể kiểm tra kế hoạch và thực thi các lệnh ở máy cục bộ hoặc bên trong một tác vụ CI.

## Thiết kế

- Cấu hình (`internal/config/config.go`) định nghĩa các profile, bước, phần phụ thuộc, biến môi trường, thời gian chờ và số lần thử lại.
- Lập kế hoạch (`internal/plan`) kiểm tra tính hợp lệ của thứ tự phụ thuộc và tạo ra kế hoạch thực thi.
- Thực thi (`internal/exec`) chạy các bước với mức độ đồng thời giới hạn, đồng thời ghi lại nhật ký và kết quả.

## Bắt đầu nhanh

Phiên bản Go 1.27.5 trở lên được khai báo trong `go.mod`. Từ bản sao mã nguồn này:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

Tạo tệp `.ranclean.yaml`:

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

Chạy CLI:

```bash
bin/ranclean doctor
bin/ranclean plan --profile default
bin/ranclean run --profile default --jobs 4
```

## CLI

| Lệnh | Tùy chọn |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

## Bản địa hóa

`ranclean` nhúng sẵn bản dịch cho 45 ngôn ngữ địa phương (20 ngôn ngữ Bậc 1, 15 ngôn ngữ châu Phi và 10 ngôn ngữ châu Á). Việc chọn ngôn ngữ tuân theo `LC_ALL`, `LC_MESSAGES` và `LANG`, đồng thời có thể ghi đè bằng `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

## Phát triển

```bash
make build
make test
make lint
make vet
```

## Giấy phép

[Apache License 2.0](../../../LICENSE).
