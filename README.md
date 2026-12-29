# Ranclean

[![CI](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/somethingwithproof/ranclean/actions/workflows/ci.yml)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=somethingwithproof_foundry&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=somethingwithproof_foundry)
[![Go minimum](https://img.shields.io/badge/Go_minimum-1.27.5-blue)](./go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](./LICENSE)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/somethingwithproof/ranclean/badge)](https://scorecard.dev/viewer/?uri=github.com/somethingwithproof/ranclean)

**Languages:** **English** · [Deutsch](docs/i18n/de/README.md) · [Español](docs/i18n/es/README.md) · [Français](docs/i18n/fr/README.md) · [Português (BR)](docs/i18n/pt-BR/README.md) · [日本語](docs/i18n/ja/README.md) · [한국어](docs/i18n/ko/README.md) · [简体中文](docs/i18n/zh-CN/README.md) · [العربية](docs/i18n/ar/README.md) · [हिन्दी](docs/i18n/hi/README.md)

<details>
<summary>All 48 languages</summary>

**Tier 1:** **English** · [Deutsch](docs/i18n/de/README.md) · [Español](docs/i18n/es/README.md) · [Français](docs/i18n/fr/README.md) · [Italiano](docs/i18n/it/README.md) · [Português (BR)](docs/i18n/pt-BR/README.md) · [Nederlands](docs/i18n/nl/README.md) · [Русский](docs/i18n/ru/README.md) · [Українська](docs/i18n/uk/README.md) · [日本語](docs/i18n/ja/README.md) · [한국어](docs/i18n/ko/README.md) · [简体中文](docs/i18n/zh-CN/README.md) · [繁體中文](docs/i18n/zh-TW/README.md) · [العربية](docs/i18n/ar/README.md) · [हिन्दी](docs/i18n/hi/README.md) · [Polski](docs/i18n/pl/README.md) · [Türkçe](docs/i18n/tr/README.md) · [Svenska](docs/i18n/sv/README.md) · [Tiếng Việt](docs/i18n/vi/README.md) · [Bahasa Indonesia](docs/i18n/id/README.md)

**African:** [Afrikaans (ZA)](docs/i18n/af-ZA/README.md) · [አማርኛ (ET)](docs/i18n/am-ET/README.md) · [العربية (مصر)](docs/i18n/ar-EG/README.md) · [العربية (المغرب)](docs/i18n/ar-MA/README.md) · [Français (MA)](docs/i18n/fr-MA/README.md) · [Français (SN)](docs/i18n/fr-SN/README.md) · [Hausa (NG)](docs/i18n/ha-NG/README.md) · [Igbo (NG)](docs/i18n/ig-NG/README.md) · [Malagasy (MG)](docs/i18n/mg-MG/README.md) · [Kinyarwanda (RW)](docs/i18n/rw-RW/README.md) · [Soomaali (SO)](docs/i18n/so-SO/README.md) · [Kiswahili (KE)](docs/i18n/sw-KE/README.md) · [isiXhosa (ZA)](docs/i18n/xh-ZA/README.md) · [Yorùbá (NG)](docs/i18n/yo-NG/README.md) · [isiZulu (ZA)](docs/i18n/zu-ZA/README.md)

**Asian:** [বাংলা](docs/i18n/bn/README.md) · [فارسی](docs/i18n/fa/README.md) · [עברית](docs/i18n/he/README.md) · [मराठी](docs/i18n/mr/README.md) · [தமிழ்](docs/i18n/ta/README.md) · [తెలుగు](docs/i18n/te/README.md) · [ไทย](docs/i18n/th/README.md) · [اردو](docs/i18n/ur/README.md) · [Bahasa Melayu](docs/i18n/ms/README.md) · [Filipino](docs/i18n/fil/README.md)

**South Slavic:** [Bosanski](docs/i18n/bs/README.md) · [Hrvatski](docs/i18n/hr/README.md) · [Српски](docs/i18n/sr/README.md)

</details>

Ranclean runs your project's checks and records exactly which code they checked. Later, `ranclean verify` tells you whether that result still covers the code in front of you. Use it when a coding agent, or a tired human, says "tests pass".

```console
$ ranclean run
Execution success (25.8s)
  ✓ lint [success] 1.4s
  ✓ test [success] 25.8s
$ ranclean verify
VERIFIED  profile default: 2 steps passed on commit ae3ad22... (tree b92ada5...)
$ echo "one more edit" >> main.go
$ ranclean verify
NOT VERIFIED  profile default
  - the code changed after the last run
```

This project was called Foundry, with a command named `anvil`, up to v0.1.1. To upgrade, rename `.foundry.yaml` to `.ranclean.yaml` and call `ranclean` instead of `anvil`. Output moved from `.foundry/out/` to `.ranclean/out/`.

## Design

- [Configuration](internal/config/config.go) defines profiles, steps, dependencies, environment variables, timeouts, and retries.
- [Planning](internal/plan) validates dependency ordering and produces the execution plan.
- [Execution](internal/exec) runs steps with bounded concurrency and records logs and results.

`shell` is the only step type, and Ranclean does not isolate the commands it runs. The `policy.allow_script_steps` setting is deprecated: it is still accepted but has no effect.

Deterministic planning means the ordering and plan representation can be reproduced for the same configuration. It does not make external commands, services, timestamps, or build artifacts deterministic.

## Quick start

Install the latest release with Go, or download an archive for Linux or
Apple silicon from [releases](https://github.com/somethingwithproof/ranclean/releases).

```bash
go install github.com/somethingwithproof/ranclean/cmd/ranclean@latest
```

To build from source instead, use a checkout. Go 1.27.5 or newer is declared in [go.mod](go.mod). From this checkout:

```bash
go build -o bin/ranclean ./cmd/ranclean
```

The checkout includes a two-step example. Try it with one worker.

```bash
bin/ranclean doctor --config examples/.ranclean.yaml
bin/ranclean plan --config examples/.ranclean.yaml
bin/ranclean run --config examples/.ranclean.yaml --jobs 1
```

The example prints `lint` and `test` to separate logs under `.ranclean/out/`.
It demonstrates dependency order. To run Go tests in your own module, add
the binary directory to your shell's search path with
`export PATH="$PWD/bin:$PATH"` from this checkout. Switch to your module
and create the following `.ranclean.yaml`.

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

```bash
ranclean doctor
ranclean plan --profile default
ranclean run --profile default --jobs 4
```

`doctor` checks the configuration, including dependency cycles in every profile, and Go availability. `plan` writes `.ranclean/out/plan.json` without running the steps. Use `plan` for inspection; the current CLI does not implement `run --dry-run` or `--verbose`.

## CLI

| Command | Options |
| --- | --- |
| `doctor` | `--config`, `--lang` |
| `plan` | `--config`, `--profile`, `--json`, `--lang` |
| `run` | `--config`, `--profile`, `--jobs`, `--keep-going`, `--step`, `--no-deps`, `--json`, `--lang` |
| `verify` | `--config`, `--profile`, `--json`, `--lang` |
| `version` | `--json`, `--lang` |

The default configuration is `.ranclean.yaml`, the default profile is `default`, and run concurrency defaults to four jobs. Commands execute with the caller's privileges. Review configuration from untrusted sources before running it.

To rerun part of a profile, name each step with `--step`. Try these commands
from the checkout with the bundled example.

```bash
cd examples
../bin/ranclean run --step test               # lint, then test
../bin/ranclean run --step test --no-deps     # test alone
../bin/ranclean run --step test --step lint   # lint runs once
```

Ranclean checks the full profile first. It includes all
prerequisites unless you pass `--no-deps`, which requires at least one
`--step`. Direct dependencies between named steps still apply. An unknown
ID lists valid choices and stops before writing a plan or running commands.
`.ranclean/out/plan.json` records the selected steps in the original
plan's execution order under `order`. Logs from earlier runs can remain.

By default, `ranclean run` cancels remaining work when a step fails.
Use `ranclean run --keep-going` to finish independent steps. If a build fails,
tests that need the build and any steps that depend on those tests are
skipped (`-`). The failed build is marked `✗`. Both modes exit with status 1
if any step fails.

When a run fails, the summary ends with the first failure and the last lines
of its log. With `--json` the same details are under `first_failure`. It names
the step that caused the failure, not the steps cancelled because of it.

### Receipts

In a Git work tree, every run writes `.ranclean/out/receipt.json`. It holds the
commit, the Git tree ID of the files that were checked, a hash of the
configuration and the result of each step. `ranclean verify` exits with status 0
only if all of these are true.

- Every step of the profile ran and passed. A run limited with `--step` counts
  only if it covered them all.
- The files are the same as when the run started, including uncommitted and
  untracked files. The steps themselves did not change them.
- The configuration is the same.

Only the latest run counts, and starting a run withdraws the previous receipt.
Because `verify` compares files instead of commits, you can commit the code you
just checked without running the checks again. If the checked code is not
committed yet, the output says `with uncommitted changes`.

`ranclean verify --json` lists each problem with a stable `code`: `no_receipt`,
`no_snapshot`, `wrong_profile`, `stale_code`, `stale_config`,
`changed_during_run`, `partial` or `failed`.

Know the limits.

- **A receipt is not signed.** It catches mistakes and stale results, not
  someone who edits the file. To decide on a merge, run the checks again in CI.
- **Files that Git ignores are not covered**, such as installed dependencies.
  Neither are tool versions, environment variables or external services.
- A submodule or nested repository with uncommitted changes gives no receipt,
  because Git does not record those changes in the tree.
- Outside Git, `run` works but writes no receipt, so `verify` fails.

### Step behavior

Each attempt of a step has a five-minute limit. Set `timeout` to a Go
duration such as `90s` to change it, or to `0s` to remove it. A step runs up
to `retries` more times after it fails. Neither value can be negative. Step
IDs name the log files, so they cannot contain `/`, `\`, or control
characters.

When a step times out, a fail-fast run stops, or `ranclean` receives SIGINT,
SIGTERM, SIGQUIT or SIGHUP, Ranclean sends SIGTERM to each running step's
process group, which normally includes the programs it started. It kills any
that remain after five seconds. A cancelled run still writes
`.ranclean/out/results.json` and exits with status 1. On Windows, Ranclean
kills only the step's own process.

On Linux and macOS, steps run without a terminal, so a command that prompts
for input fails instead of waiting. Suspending `ranclean` with Ctrl-Z does not
pause running steps.

Ranclean cannot stop a program that moves to its own session or process group.
Examples are daemons, jobs started after `set -m`, and commands that a shell
step runs through GNU `timeout` without `--foreground`. It also does not stop a background
program left behind by a step that already finished: stop it in the same step.

In a container, run `ranclean` under an init process, for example with
`docker run --init`. Otherwise exited programs can linger and make each
cancelled step wait the full five seconds.

`plan.json`, `results.json` and `receipt.json` are replaced only once they are complete.
`plan.json` includes each step's `env` values and command, so do not put
secrets in the configuration. Pass them through the caller's environment.
`results.json` can include the end of a failed step's log.

## Localization

`ranclean` ships with embedded translations for 48 locales: 20 Tier 1 (`en`, `de`, `es`, `fr`, `it`, `pt-BR`, `nl`, `ru`, `uk`, `ja`, `ko`, `zh-CN`, `zh-TW`, `ar`, `hi`, `pl`, `tr`, `sv`, `vi`, `id`), 15 African (`af-ZA`, `am-ET`, `ar-EG`, `ar-MA`, `fr-MA`, `fr-SN`, `ha-NG`, `ig-NG`, `mg-MG`, `rw-RW`, `so-SO`, `sw-KE`, `xh-ZA`, `yo-NG`, `zu-ZA`), 10 Asian (`bn`, `fa`, `he`, `mr`, `ta`, `te`, `th`, `ur`, `ms`, `fil`), and 3 South Slavic (`bs`, `hr`, `sr`), with RTL support for `ar`, `ar-EG`, `ar-MA`, `fa`, `he`, and `ur`. The `verify` command and the receipt messages are in English only for now, and the localized READMEs do not describe them. Localized READMEs for all 47 non-English locales live under `docs/i18n/<locale>/README.md`.

Locale selection follows standard POSIX precedence (`LC_ALL`, then `LC_MESSAGES`, then `LANG`) and can be overridden with `--lang`:

```bash
ranclean --lang de doctor
LANG=ja_JP.UTF-8 ranclean version
```

Unset, `C`, `POSIX`, and unrecognized locales default to English.

## Development

```bash
make build
make test
make coverage   # fails if the tests miss any statement
make lint
make vet
make vuln       # needs network access
```

To run them all as CI does, use `bin/ranclean run --keep-going` and then
`bin/ranclean verify`. This also needs golangci-lint and ShellCheck. The steps
are in [.ranclean.yaml](.ranclean.yaml).

See the [Makefile](Makefile) for the exact commands and [tests](internal) for configuration, planning, and execution behavior. Linting requires golangci-lint installed separately.

## Packaging and roadmap

Run `make package` on the target host with Go, Bash, tar and shasum.
It builds for the current platform, creates `dist/ranclean.tar.gz` and
`dist/SHA256SUMS`, then extracts the archive and checks both example logs.
If the check fails, discard the candidate. The example commands only print
their names.

For a release, start from a clean checkout of the intended tag. Run
`make coverage`, `make vet`, `make lint`, `make vuln` and `make package`. Check that
`bin/ranclean version` identifies the intended tag and commit. Keep each
platform's archive and checksum together in a separate directory.
Verify a downloaded copy with `shasum -a 256 -c SHA256SUMS` in that directory.
Packaging does not publish a release. To publish one, see
[Contributing](.github/CONTRIBUTING.md#publish-a-release).

Download the artifact for your platform from a successful CI run within
seven days. Each name ends with the run attempt number.

| Platform | Artifact |
| --- | --- |
| Linux x86-64 | `ranclean-linux-amd64-<attempt>` |
| Linux ARM64 | `ranclean-linux-arm64-<attempt>` |
| macOS on Apple silicon | `ranclean-darwin-arm64-<attempt>` |

Unzip the artifact into an empty directory. Only run binaries from sources
you trust. Check the archive and try a targeted run with Bash and jq.

```bash
shasum -a 256 -c SHA256SUMS &&
  tar -xzf ranclean.tar.gz &&
  ./ranclean run --config examples/.ranclean.yaml --step test --no-deps --json &&
  jq '.order' .ranclean/out/plan.json
```

The plan should contain only `["test"]`. Each
[download check](.github/workflows/package.yml) runs on a fresh runner
without a checkout. It verifies the full commit and, on tag pushes, the tag.
For pull requests the commit identifies the test merge. CI compares the
saved results with standard output and checks which commands actually ran.
When a prerequisite fails, its dependent must stay skipped while an
independent selected step finishes under `--keep-going`.

Release archives are named `ranclean-<tag>-<platform>.tar.gz`. To check that this
repository's workflow built one, run
`gh attestation verify <archive> --repo somethingwithproof/ranclean`.

## License

[Apache License 2.0](LICENSE).
