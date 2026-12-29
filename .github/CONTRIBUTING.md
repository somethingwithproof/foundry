# Contributing to Ranclean

Thank you for your interest in contributing to Ranclean!

## Development Setup

1. Clone the repository with `git clone https://github.com/somethingwithproof/ranclean.git`.
2. Install Go 1.27.5 or newer
3. Install golangci-lint: `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`
4. Run tests: `make test`, or `make coverage` to list statements they miss
5. Run linter: `make lint`

## Verify a release candidate

CI builds Linux x86-64, Linux ARM64 and macOS ARM64 packages on pull
requests, pushes to main and tags beginning with `v` and a digit.
Use letters, digits, periods, underscores, plus signs or hyphens in the
remainder, for example `v1.2.3-rc.1`. A fresh runner verifies the
checksum, the exact tag and the full commit ID before running the example.

To rehearse locally from a clean checkout of the intended tag, choose its
exact name and run these commands from the repository root with Bash,
Go, Make, tar, shasum and jq installed.

```bash
tag=v1.2.3-rc.1
[[ "$tag" =~ ^v[0-9][A-Za-z0-9.+_-]*$ ]] &&
  worktree_state=$(git status --porcelain) && test -z "$worktree_state" &&
  sha=$(git rev-parse --verify "refs/tags/$tag^{commit}") &&
  test "$sha" = "$(git rev-parse HEAD)" &&
  make package VERSION="$tag" COMMIT="$sha" &&
  preview=$(mktemp -d dist/preview.XXXXXXXX) &&
  tar -xzf dist/ranclean.tar.gz -C "$preview" &&
  "$preview/ranclean" version --json |
    jq -e --arg tag "$tag" --arg sha "$sha" '.version == $tag and .commit == $sha'
```

The final check prints `true` only for a matching tag and commit.
For packages built from Git, `build_date` defaults to the commit time in
UTC. Ordinary builds still use the build time. If you supply `DATE`, pass
the same value on each build.

CI runs `make package` in two checkout paths on the same runner and compares
both the executable and the compressed archive byte for byte. To repeat
this check, run the commands above in two clean checkouts of the same tag.
Use the same Go toolchain, operating system, architecture and build settings.
Compare the two `dist/ranclean.tar.gz` files with `cmp`. Stop if they differ.

Download the
[CI artifact](../README.md#packaging-and-roadmap) within seven days.

### Publish a release

From an up-to-date `main` with passing CI, sign and push the version tag.
Replace `vX.Y.Z` with the new version.

```bash
tag=vX.Y.Z
git tag -s "$tag" -m "Ranclean ${tag#v}" &&
  git verify-tag "$tag" &&
  git push origin "refs/tags/$tag"
```

The tag starts CI. After lint, tests and the download checks pass on every
platform, the release job confirms that the tag is a semantic version on
`main` and that GitHub can verify its signature. It then attests the
archives, uploads them to a draft and publishes the draft. If a step fails,
rerun the workflow to resume. A published release is never changed, so use a
new version to correct one.

## Commit Messages

We use [Conventional Commits](https://www.conventionalcommits.org/):

- `feat:` new feature
- `fix:` bug fix
- `docs:` documentation
- `test:` tests
- `refactor:` code restructuring
- `chore:` maintenance

## Pull Request Process

1. Fork the repo and create a feature branch from `main`
2. Write tests for new functionality
3. Ensure `make all` passes (lint + coverage + build). CI requires every statement to be tested on Linux and macOS.
4. Open a PR with a clear description
5. Link related issues using `Closes #XX`

## Code Standards

- Follow the [Google Go Style Guide](https://google.github.io/styleguide/go/)
- Use `slog` for structured logging
- Wrap errors with `fmt.Errorf("context: %w", err)`
- No globals, no panics, no init() functions
- All exported types and functions must have doc comments
