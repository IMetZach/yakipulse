# Changelog

All notable changes to YakiPulse are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html)
for git tags (`v0.1.0`, `v0.1.1`). Untagged builds still read `VERSION`
(`0.1.0-dev` until a later cut changes that file).

`CHANGELOG.md` is a running log edited in git. Workflows must not generate,
replace, or overwrite it. GitHub Release notes created with `--generate-notes`
are separate from this file.

## [Unreleased]

### Added

- `CHANGELOG.md` now follows Keep a Changelog: Unreleased at the top, newest
  dated versions first, and compare links. `AGENTS.md`, `CONTRIBUTING.md`, and
  `BUILD.md` record the running-log convention for later changes.

### Fixed

- Header-repair confirmation is a focused Yes/No modal. Tab, arrows, `y`/`n`,
  Enter, and Esc work; opt-in mouse can click a button; Ctrl+P and Ctrl+K stay
  blocked while the modal is open. A terminal resize recenters one overlay
  instead of leaving a stale copy. ([#13](https://github.com/IMetZach/yakipulse/pull/13))

## [0.1.1] - 2026-12-22

Second tagged release. Packages and `--version` stamps use `0.1.1`. Compare
with [v0.1.0](https://github.com/IMetZach/yakipulse/compare/v0.1.0...v0.1.1).

### Changed

- A `v*` tag stamps the tag version (leading `v` stripped) into ldflags,
  `.deb`, RPM, macOS tarballs, and generated `yakipulse.rb`, instead of the
  development `VERSION` file. Untagged packaging still uses `0.1.0-dev`.
  ([#12](https://github.com/IMetZach/yakipulse/pull/12))

### Fixed

- The macOS Homebrew CI job installs the formula from a temporary local tap
  (`local/yakipulse`) instead of a path install that Homebrew rejected as an
  invalid tap name. ([#12](https://github.com/IMetZach/yakipulse/pull/12))

## [0.1.0] - 2026-12-22

First tagged release. The tagged tree still had `VERSION` = `0.1.0-dev`, so
the published package filenames and Homebrew tarball names used `0.1.0-dev` /
`0.1.0.dev`. The git tag and GitHub Release name are `v0.1.0`. Full history
through packaging is on
[v0.1.0](https://github.com/IMetZach/yakipulse/commits/v0.1.0).

### Added

- Phase 01 foundation: Go module (`go 1.27`, no `toolchain` line), `VERSION`,
  changelog, Linux/macOS CI, Batocera / ES-DE / OnionOS folder-standard
  presets, TOML config and Replay schema, and a CLI skeleton (`version`,
  `standards`, `replay list`). Config rejects `headers.auto_strip`.
  ([#1](https://github.com/IMetZach/yakipulse/pull/1))
- Phase 02 DAT ingestion: Logiqx XML, ClrMamePro `.dat`, MAME `-listxml`,
  zipped DATs, content-based format detection, directory scanning, hash
  indexes, and `yakipulse dat list` / `dat inspect`. Zip loading enforces
  size, entry-count, and compression-ratio limits and rejects unsafe member
  paths and nested zips. ([#2](https://github.com/IMetZach/yakipulse/pull/2))
- Phase 03 hashing and archives: source-tree walking, CRC32 / MD5 / SHA-1,
  zip and 7z members, headerless payload hashes for NES iNES / NES 2.0, FDS,
  SNES SMC/SWC, Atari 7800, Atari Lynx, and PC Engine, archive safety guards,
  and `yakipulse hash inspect`. Headers are never stripped or rewritten.
  ([#3](https://github.com/IMetZach/yakipulse/pull/3))
- Phase 04 header audit: NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800 /
  Lynx, PC Engine, and N64 byte-order reports; dirty bytes, size mismatches,
  and checksum problems; shared header detection with hashing; and
  `yakipulse audit inspect`. Headers are never stripped or rewritten.
  ([#4](https://github.com/IMetZach/yakipulse/pull/4))
- Phase 05 matching and 1G1R: DAT hash matching for files and archive
  members, headerless payload matching, configurable region preferences and
  parent/clone resolution, MAME/FBNeo `fullnonmerged` / `nonmerged` /
  `split` / `merged` sets with BIOS and device ROMs, and
  `yakipulse match inspect`. ([#5](https://github.com/IMetZach/yakipulse/pull/5))
- Phase 06 sort engine: copy or move matched dumps into folder-standard
  output directories, source priority, uniform zip / 7z / raw conversion with
  per-system overrides, duplicate and unmatched policies, multi-duplicate
  numbering, dry-run, and `yakipulse sort`. Dump bytes are stored unchanged.
  ([#6](https://github.com/IMetZach/yakipulse/pull/6))
- Phase 07 playlists, Replays, and notifications: RetroArch `.lpl` playlists
  for sorted games, headless `yakipulse replay <name>` with `--dry-run`, and
  completion/error notices through LibNuri/notify to
  `MOCHIMUX_NOTIFY_SOCKET`. A missing socket is skipped and does not fail the
  run. ([#7](https://github.com/IMetZach/yakipulse/pull/7))
- Phase 08 TUI and suite surface: Daifuku TUI with Tokyo Night themes,
  Command Palette (`Ctrl+P`), Quick Switcher (`Ctrl+K`), LibNuri file-browser
  overlay, opt-in mouse tracking, explicit header repair that writes a backup
  and a new file, and a stdio MCP server that stays off unless `mcp.enabled`
  is true. Headers are never silently stripped or rewritten.
  ([#8](https://github.com/IMetZach/yakipulse/pull/8))
- Phase 09 Redump disc matching: `.bin`/`.cue`, `.iso`, `.chd`, `.rvz`,
  `.cso`, and `.pbp`. Compressed containers decode to raw tracks before
  hashing. Cue text and line endings are tolerated. Dreamcast GDI and cue/bin
  CHD layouts stay distinct. Multi-file bin/cue sets stay intact when sorted.
  ([#9](https://github.com/IMetZach/yakipulse/pull/9))
- Phase 10 multi-disc playlists: games tagged `(Disc 1)`, `(Disc 2)`, and
  similar markers are grouped in disc order across single-file images and
  bin/cue sets. Sort writes `.m3u` playlists with clean relative paths.
  Batocera and ES-DE default to a `<Game>.m3u/` folder; `m3u_subfolder =
  false` writes a flat `.m3u` beside the discs. RetroArch `.lpl` entries
  point at the `.m3u`. Dry-run, Replays, the TUI sort plan, and MCP
  inspect/plan include the playlists.
  ([#10](https://github.com/IMetZach/yakipulse/pull/10))
- Packaging: About and `yakipulse version` / `--version` report version,
  commit, build date, MIT, and suite/repo info, with `-ldflags` stamps.
  Homebrew, RPM, and `.deb` targets install a static binary, man page, and
  shell completions. Pull request CI verifies those artifacts; a `v*` tag
  attaches them to a GitHub Release.
  ([#11](https://github.com/IMetZach/yakipulse/pull/11))

### Fixed

- Cue/GDI track lookup returns the on-disk filename, with case-insensitive
  matching after an exact entry is missing, so hashing and sheet resolution
  work on case-insensitive filesystems.
  ([#10](https://github.com/IMetZach/yakipulse/pull/10))
- Archive size caps are typed as `int64` so the `armhf` cross-build compiles
  on 32-bit ARM. ([#11](https://github.com/IMetZach/yakipulse/pull/11))

[Unreleased]: https://github.com/IMetZach/yakipulse/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/IMetZach/yakipulse/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/IMetZach/yakipulse/commits/v0.1.0
