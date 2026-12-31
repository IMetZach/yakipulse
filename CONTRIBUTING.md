# Contributing to YakiPulse

YakiPulse is a terminal ROM sorter and auditor in the NuriNet suite. Open a
pull request against `main`. Do not merge, tag, or publish a Release from a
feature branch unless the maintainer asks.

## Changelog

`CHANGELOG.md` is a running log in [Keep a Changelog](https://keepachangelog.com/en/1.1.0/)
form. Future agents and contributors follow [AGENTS.md](AGENTS.md).

- Keep `## [Unreleased]` at the top.
- Record notable changes in that pull request under Unreleased, newest
  first after release, using Added / Changed / Deprecated / Removed /
  Fixed / Security.
- Use ISO dates on released versions and keep the compare links at the
  bottom of the file.
- Do not generate the file from `git log` or from GitHub `--generate-notes`.
  Workflows must not overwrite `CHANGELOG.md`.

On a tagged release, move Unreleased into a dated version section, restore
an empty Unreleased heading, and update the compare links. See
[BUILD.md](BUILD.md#release-process).

## Go version

The `go` line in `go.mod` is major.minor only (`go 1.27`). Do not add a
patch version and do not add a `toolchain` line. CI and local builds use
`GOTOOLCHAIN=local`. A Go bump moves every NuriNet module together; do not
raise the line in this repository alone.

## Tests

```bash
gofmt -l .
go mod tidy -diff
GOTOOLCHAIN=local CGO_ENABLED=0 go vet ./...
GOTOOLCHAIN=local CGO_ENABLED=0 go test ./...
go test -race -count=1 ./...
GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0 go build ./...
make package-dry-run
```

Headers are never silently stripped or rewritten. Repair writes a backup
and a new file.
