# Agent instructions

YakiPulse (`yakipulse`) is a terminal ROM sorter and auditor. Part of the
NuriNet suite. Human install and CLI notes live in [README.md](README.md).
Build and packaging live in [BUILD.md](BUILD.md). Contribution and release
rules live in [CONTRIBUTING.md](CONTRIBUTING.md).

## Changelog running log

`CHANGELOG.md` is the source of truth for notable changes. Keep it as a
running log:

- Follow [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Newest
  entries first. Keep `[Unreleased]` at the top, even when it is empty.
- Every pull request that changes user-visible behavior, packaging, or
  documented agent/contributor rules updates `CHANGELOG.md` in the same
  change. Add bullets under `Unreleased`, grouped as Added, Changed,
  Deprecated, Removed, Fixed, or Security. Omit empty groups.
- Write what a user would notice. Do not paste git logs, merge commits, or
  CI job names unless the change itself is the CI or packaging fix.
- Dated version sections use ISO dates (`YYYY-MM-DD`) and Keep a Changelog
  headings such as `## [0.1.1] - 2026-12-22`. Keep the compare links at the
  bottom of the file current.
- When a release is cut, move the `Unreleased` bullets into a new dated
  version section, restore an empty `Unreleased` heading, and point
  `[Unreleased]` at `compare/<new-tag>...HEAD`. Do not rewrite older
  version sections except to correct a factual error.
- GitHub Release notes from `gh release create --generate-notes` are not a
  substitute for this file.

## Do not overwrite CHANGELOG.md

No workflow, script, or release job may generate, replace, truncate, or
commit `CHANGELOG.md`. Packaging may copy the committed file into packages
(`scripts/package.sh` already does). `.github/workflows/release.yml` may
create GitHub Release notes; it must leave `CHANGELOG.md` untouched.

If a later change would make a workflow write this file, stop and keep the
edit in git instead.

## Go version

The `go` line in `go.mod` is major.minor only (`go 1.27`). Do not add a
patch (`go 1.27.4`) and do not add a `toolchain` line. Build and test with
`GOTOOLCHAIN=local`. Never bump the `go` line in this repository alone.

## Releases

Do not merge, tag, or publish a Release unless the user explicitly asks.
