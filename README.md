# YakiPulse

YakiPulse (`yakipulse`) is a terminal ROM sorter and auditor for emulators. It matches DATs, applies 1G1R and region preferences, audits ROM headers without silently rewriting them, and can replay a saved sort from the CLI. Drawing goes through [Daifuku](https://github.com/IMetZach/daifuku). Shared suite packages come from [LibNuri](https://github.com/IMetZach/LibNuri). Part of the NuriNet suite.

**Phase 05** matches hashed dumps against ingested DATs, applies 1G1R region preferences, and expands MAME/FBNeo set modes. Headered dumps match through the headerless payload hash. Headers are never stripped or rewritten; audit flags stay attached to match results. The sort engine and the TUI land in later phases. See [docs/plans/build-plan.md](docs/plans/build-plan.md).

## License

MIT. See [LICENSE](LICENSE). Dependencies are permissive (MIT, BSD, Apache-2.0, ISC).

## Build

```bash
GOTOOLCHAIN=local CGO_ENABLED=0 go build -o yakipulse ./cmd/yakipulse
```

The module is `go 1.27` with no `toolchain` line. Builds are offline (`GOTOOLCHAIN=local`) and do not use cgo.

## CLI (Phase 05)

```bash
./yakipulse --version
./yakipulse standards
./yakipulse replay list
./yakipulse dat list --dir ~/dats
./yakipulse dat inspect --dir ~/dats "Nintendo - Nintendo Entertainment System"
./yakipulse hash inspect ~/roms/nes
./yakipulse audit inspect ~/roms/nes
./yakipulse match inspect --dir ~/dats ~/roms/nes
./yakipulse --help
```

`dat list` and `dat inspect` read `dat_dir` from config when `--dir` is omitted. Format detection uses file content, so a No-Intro `.dat` that is actually Logiqx XML still loads.

`hash inspect` walks a file, archive, or directory and prints CRC32, MD5, SHA-1, and size. For NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800, Atari Lynx, and PC Engine dumps it also prints the headerless payload hash.

`audit inspect` walks the same paths and reports header status for NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800, Atari Lynx, PC Engine, and N64 byte order. Dirty bytes, size mismatches, checksum problems, and non-canonical N64 dumps are flagged. Headers are never stripped or rewritten.

`match inspect` hashes the same paths and matches each dump against DATs in `--dir` or config `dat_dir`. Headered cartridge dumps match on the headerless payload hash. 1G1R keeps one regional dump per parent/clone group using `region_priority`. Arcade sets expand `fullnonmerged`, `nonmerged`, `split`, and `merged` layouts, including BIOS and device ROMs.

Saved Replays live under `~/.config/yakipulse/replays/<name>.toml` (or `$XDG_CONFIG_HOME/yakipulse/replays/`).

## Folder standards

| Preset | Examples |
|--------|----------|
| `batocera` | `nes`, `snes`, `megadrive`, `megacd`, `lynx`, `wswan`, `pcengine`, `mame`, `fbneo` |
| `es-de` | `genesis`, `segacd`, `atarilynx`, `gc`, `n3ds`, `wonderswan`, `tg16`, `arcade` |
| `onion` | `FC`, `SFC`, `MD`, `PS`, `ARCADE` |

Per-system folder overrides in config replace the preset name for that canonical system ID.

## Config

Default path: `~/.config/yakipulse/config.toml`.

```toml
output_dir = "~/roms"
dat_dir = "~/dats"
folder_standard = "batocera"   # batocera | es-de | onion
source_priority = "archived"   # archived | extracted
uniform_archive = "none"       # none | raw | zip | 7z
duplicate_policy = "leave"     # leave | move | delete
multi_duplicate_policy = "numbered"  # numbered | delete_extras
unmatched_policy = "leave"     # leave | move
one_game_one_rom = true
region_priority = ["USA", "Europe", "World", "Japan"]
set_mode = "split"             # fullnonmerged | nonmerged | split | merged
theme = "tokyo-night"          # tokyo-night | tokyo-night-storm | tokyo-night-light

[folders]
nes = "nes"

[archives]
mame = "zip"

[headers]
audit = true
# auto_strip is rejected: headers are never silently stripped or rewritten

[mcp]
enabled = false
```

## Test

```bash
gofmt -l .
go mod tidy -diff
GOTOOLCHAIN=local CGO_ENABLED=0 go vet ./...
GOTOOLCHAIN=local CGO_ENABLED=0 go test ./...
go test -race -count=1 ./...
GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0 go build ./...
```

GitHub Actions runs this set on Linux and macOS (`.github/workflows/test.yml`).
