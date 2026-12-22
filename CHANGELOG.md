# Changelog

## 0.1.0-dev — 2026-12-21

- Phase 01 foundation: Go module, folder-standard presets, TOML config and Replay schema, and a CLI skeleton (`version`, `standards`, `replay list`).
- Phase 02 DAT ingestion: Logiqx XML, ClrMamePro `.dat`, MAME `-listxml`, zipped DATs, directory scanning, hash indexes, and `yakipulse dat list` / `dat inspect`.
- Phase 03 hashing and archives: source-tree walking, CRC32/MD5/SHA-1, zip and 7z members, headerless payload hashes, archive safety guards, and `yakipulse hash inspect`.
- Phase 04 header audit: NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800 / Lynx, PC Engine, and N64 byte-order reports, shared header detection, and `yakipulse audit inspect`. Headers are never stripped or rewritten.
- Phase 05 matching and 1G1R: DAT hash matching for files and archive members, headerless payload matching, configurable region preferences and parent/clone resolution, MAME/FBNeo `fullnonmerged` / `nonmerged` / `split` / `merged` sets with BIOS and device ROMs, and `yakipulse match inspect`. Headers are never stripped or rewritten.
- Phase 06 sort engine: copy or move matched dumps into folder-standard output directories, source priority, uniform zip/7z/raw conversion with per-system overrides, duplicate and unmatched policies, multi-duplicate numbering, dry-run, and `yakipulse sort`. Headers are never stripped or rewritten.
- Phase 07 playlists, Replays, and notifications: RetroArch `.lpl` playlists for sorted games, headless `yakipulse replay <name>` with `--dry-run`, and completion/error notices through LibNuri/notify to `MOCHIMUX_NOTIFY_SOCKET`. Missing sockets degrade cleanly. Headers are never stripped or rewritten.
- Phase 08 TUI and suite surface: Daifuku TUI with Tokyo Night themes, Command Palette (`Ctrl+P`), Quick Switcher (`Ctrl+K`), LibNuri file-browser overlay, opt-in mouse tracking, explicit header repair that writes backups and new files, and a stdio MCP server that stays off unless `mcp.enabled` is true. Headers are never silently stripped or rewritten.
- Phase 09 Redump disc matching: `.bin`/`.cue`, `.iso`, `.chd`, `.rvz`, `.cso`, and `.pbp`. Compressed containers decode to raw tracks before hashing. Cue text and line endings are tolerated. Dreamcast GDI and cue/bin CHD layouts stay distinct. Multi-file bin/cue sets stay intact when sorted.
- Phase 10 multi-disc playlists: games tagged `(Disc 1)`, `(Disc 2)`, and similar markers are grouped in disc order across single-file images and bin/cue sets. Sort writes `.m3u` playlists with clean relative paths. Batocera and ES-DE default to a `<Game>.m3u/` folder; `m3u_subfolder = false` writes a flat `.m3u` beside the discs. RetroArch `.lpl` entries point at the `.m3u`. Dry-run, Replays, the TUI sort plan, and MCP inspect/plan include the playlists.
