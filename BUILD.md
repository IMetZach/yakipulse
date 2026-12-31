# Build and package YakiPulse

## Go version

The `go` line in `go.mod` is major.minor only (`go 1.27`). Do not add a patch (`go 1.27.4`) and do not add a `toolchain` line. CI and packaging set `GOTOOLCHAIN=local` and `CGO_ENABLED=0`. Never bump the `go` line in this repository alone; every NuriNet module moves together.

## Binary

```bash
make build
./bin/yakipulse --version
```

`make build` stamps `VERSION`, the git commit, and the UTC build date. A tagged release passes `VERSION` from the git tag with the leading `v` removed (`v0.1.1` stamps `0.1.1`). Untagged builds keep the `VERSION` file.

```text
-X github.com/IMetZach/yakipulse/internal/version.stamped=$(VERSION)
-X github.com/IMetZach/yakipulse/internal/version.commit=<git>
-X github.com/IMetZach/yakipulse/internal/version.date=<YYYY-MM-DD>
```

A packaged binary in `/usr/bin` has no `VERSION` file beside it, so the stamp is required. An unstamped binary reads `VERSION` from the working directory, the executable directory, and their parents.

## Packages

| Target | Command | Architectures |
|--------|---------|---------------|
| Cross binaries | `make dist` | darwin `arm64`/`amd64`, linux `amd64`/`arm64`/`arm` (`GOARM=6`) |
| `.deb` | `make deb` | `amd64`, `arm64`, `armhf` |
| RPM | `make rpm` | `x86_64` (Fedora and openSUSE) |
| Homebrew | `make homebrew` | darwin `arm64`/`amd64` tarballs and `dist/yakipulse.rb` |
| Verify | `make package-dry-run` | host `.deb`, RPM, Homebrew formula, stamped `--version`. Override with `VERSION=0.1.1` to match a tag. |

Packages install `/usr/bin/yakipulse`, the man page `docs/yakipulse.1`, and bash/zsh/fish completions. License metadata is MIT. Distro source builds use `packaging/debian/` and `packaging/rpm/yakipulse.spec` with `GOTOOLCHAIN=local` and `CGO_ENABLED=0`. `packaging/nfpm.yaml` records the same file list.

Pull request CI verifies those artifacts and does not publish a Release. The macOS Homebrew job taps `local/yakipulse`, copies `packaging/homebrew/yakipulse.rb` into that tap, and runs `brew install --build-from-source --HEAD`. A `v*` tag runs `.github/workflows/release.yml`, stamps the tag version into every package, and attaches the artifacts.

## Release process

Notable changes live in [CHANGELOG.md](CHANGELOG.md), a running
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) log. Agents and
contributors update `Unreleased` in the same pull request as the change.
See [AGENTS.md](AGENTS.md) and [CONTRIBUTING.md](CONTRIBUTING.md).

A tagged cut, only when the maintainer asks:

1. Move `Unreleased` bullets into a new dated `## [x.y.z] - YYYY-MM-DD`
   section, restore an empty `Unreleased` heading, and update the compare
   links at the bottom of `CHANGELOG.md`.
2. Commit that changelog (and `VERSION` only if that cut changes the
   development stamp). Do not let CI rewrite `CHANGELOG.md`.
3. Push an annotated `v*` tag. `.github/workflows/release.yml` stamps the
   tag version into packages and may create GitHub Release notes with
   `--generate-notes`. Those notes are not `CHANGELOG.md`.
4. Workflows copy or attach files; they must not generate, replace, or
   commit `CHANGELOG.md`. `scripts/package.sh` copies the committed file
   into `.deb` / RPM documentation.

`CHANGELOG.md` already has sections for [0.1.0](https://github.com/IMetZach/yakipulse/releases/tag/v0.1.0)
and [0.1.1](https://github.com/IMetZach/yakipulse/releases/tag/v0.1.1).
