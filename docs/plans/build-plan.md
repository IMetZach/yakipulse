# YakiPulse build plan

YakiPulse is delivered in PR-sized phases. Stage 1 covers cartridge and arcade sets. Stage 2 adds disc-based systems. Each phase should stay reviewable on its own.

## Stage 1 — Cartridge and arcade

### Phase 01 — Foundation
Go module (`go 1.27`, no `toolchain` line), `VERSION`, changelog, CI, folder-standard presets (Batocera, ES-DE, OnionOS), TOML config and Replay schema, and the CLI skeleton (`version`, `standards`, `replay list`).

### Phase 02 — DAT ingestion
Read Logiqx XML, ClrMamePro `.dat`, MAME `-listxml`, and zipped DATs from the configured DAT directory. Normalize games, ROMs, CRC/MD5/SHA-1, and parent/clone links.

### Phase 03 — Hashing and archives
Walk source trees, hash files, and open `.zip` / `.7z` members. Match through the headerless payload hash so dirty or missing headers still identify a ROM.

### Phase 04 — Header audit
Detect and flag NES iNES / NES 2.0, FDS, SNES SMC/SWC, Atari 7800 / Lynx, PC Engine, and N64 byte-order headers. Never silently strip or rewrite a header. Report dirty bytes, size mismatches, and checksum problems.

### Phase 05 — Matching and 1G1R
Match hashed files against ingested DATs. Apply 1G1R and region preferences. Handle MAME/FBNeo `fullnonmerged`, `nonmerged`, `split`, and `merged` sets, including BIOS and device ROMs.

### Phase 06 — Sort engine
Copy or move matched files into the output directory using the selected folder standard and overrides. Honor source priority, uniform archive format (with per-system overrides), duplicate policy, multi-duplicate numbering, and unmatched `leave` / `move`. Dry-run before destructive actions.

### Phase 07 — Playlists, Replays, notifications
Write RetroArch `.lpl` playlists. Run a saved Replay headlessly (`yakipulse replay <name>`, `--dry-run`). Send completion and error notices through `LibNuri/notify` to `MOCHIMUX_NOTIFY_SOCKET`.

### Phase 08 — TUI and suite surface
Daifuku TUI with Tokyo Night themes, Command Palette (`Ctrl+P`), Quick Switcher (`Ctrl+K`), safe per-file or bulk header repair (backup or new file, never clobber in place), and the stdio MCP server (off unless `mcp.enabled`).

## Stage 2 — Disc systems

### Phase 09 — Redump matching
Match `.bin`/`.cue`, `.iso`, `.chd`, `.rvz`, `.cso`, and `.pbp`. Decode compressed containers to raw tracks for hashing. Tolerate cue text and line-ending differences, and track-boundary quirks such as Dreamcast GDI versus cue/bin CHDs.

### Phase 10 — Multi-disc playlists
Group multi-disc games into `.m3u` files, with an optional Batocera / ES-DE `.m3u` subfolder layout.

## Later

### Packaging
Homebrew, RPM, and `.deb` targets. About screen, tagged releases, and packaging CI. Implemented: stamped About/`--version`, man page, completions, package configs, PR verification CI, and a `v*` release workflow that attaches artifacts. No tag or Release is created by this phase.
