# Changelog

## 0.1.0-dev — 2026-12-21

- Phase 01 foundation: Go module, folder-standard presets, TOML config and Replay schema, and a CLI skeleton (`version`, `standards`, `replay list`).
- Phase 02 DAT ingestion: Logiqx XML, ClrMamePro `.dat`, MAME `-listxml`, zipped DATs, directory scanning, hash indexes, and `yakipulse dat list` / `dat inspect`.
- Phase 03 hashing and archives: source-tree walking, CRC32/MD5/SHA-1, zip and 7z members, headerless payload hashes, archive safety guards, and `yakipulse hash inspect`.
- Phase 04 header audit: NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800 / Lynx, PC Engine, and N64 byte-order reports, shared header detection, and `yakipulse audit inspect`. Headers are never stripped or rewritten.
