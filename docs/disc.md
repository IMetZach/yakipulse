# Redump disc images

YakiPulse Phase 09 matches Redump dumps from `.bin`/`.cue`, `.iso`, `.chd`,
`.rvz`, `.cso`, and `.pbp`. Compressed containers are decoded to the same
raw track or ISO bytes a Redump DAT records. Source files are never
rewritten.

## What is hashed

| Input | Hash payload |
|-------|----------------|
| `.iso` | The ISO file bytes |
| `.bin` referenced by a `.cue` or `.gdi` | The track file bytes |
| `.cue` / `.gdi` given as a path | Each referenced dump, with filename case and line endings ignored |
| `.chd` | Decoded CD tracks, DVD ISO, or Dreamcast GD-ROM tracks |
| `.rvz` | Reconstructed GameCube/Wii ISO |
| `.cso` | Inflated ISO blocks |
| `.pbp` | Uncompressed `DATA.PSAR` ISO, or the ISO inside `PSISOIMG0000` |

A directory scan hashes `.bin` and `.iso` files and skips `.cue` / `.gdi`
sheets so the sheets are not reported as unmatched ROMs. The sort engine
still finds those sheets and keeps every member of the set together.

## Decoders

All decoding is pure Go. Builds use `CGO_ENABLED=0`. No Cgo and no
copyleft libraries are used.

- **CHD** — [`github.com/lcmps/chdman-go`](https://github.com/lcmps/chdman-go) v0.0.3, BSD-3-Clause. CD images are extracted to split `.bin` tracks. DVD images are extracted to ISO. Dreamcast GD-ROM images are read as logical 2448-byte frames and split with the `CHGD` track table so GDI layout is kept. Audio sectors stored big-endian in the CHD are swapped back to the little-endian dump order.
- **RVZ** — [`github.com/bodgit/rvz`](https://github.com/bodgit/rvz) v1.0.3, BSD-3-Clause. The reader reconstructs the ISO. GameCube images are covered by the synthetic fixtures. Wii RVZ images that need hash exceptions may be limited by that library.
- **CSO** — decoded in `internal/disc` with `compress/flate` and `compress/zlib`.
- **PBP** — decoded in `internal/disc` with the standard library. Encrypted or `NPUMDIMG`-compressed PBP images are rejected.

Cue sheets accept a UTF-8 BOM, `\r\n` or `\n`, extra whitespace, quoted or
unquoted names, and filename case differences when resolving dumps beside
the sheet.

## Dreamcast GDI versus cue/bin CHD

A GD-ROM CHD stores high-density tracks as 2048-byte (or other GDI) sectors
in 2448-byte frames. A cue/bin CHD of the same cooked data expanded to
2352-byte sectors is a different layout and hashes differently. Matching
keeps those layouts separate.

## Sort

Matched compressed containers are copied, moved, or archived as the
container file. Multi-file `.bin`/`.cue` and GDI sets keep their original
basenames so the sheet still names the dumps. When the output format is
zip or 7z, the whole set is written as one archive.

## Multi-disc playlists

Dumps and DAT names tagged `(Disc 1)`, `(Disc 2)`, `(Disc 1 of 2)`,
`[Disc 2]`, `(Disk 1)`, or `(CD 1)` are grouped by the title that remains
after the tag is removed. A group with two or more discs writes
`<Game>.m3u` listing each entry in disc order. Single-file images list
the image; cue and GDI sets list the sheet. Paths inside the playlist
are clean relative names.

`m3u_subfolder` chooses the layout. When it is omitted, Batocera and
ES-DE place the discs and the playlist in `<Game>.m3u/`. OnionOS keeps a
flat `.m3u` beside the discs. `m3u_subfolder = false` forces the flat
layout. Dry-run plans the playlist and writes nothing. RetroArch `.lpl`
entries point at the `.m3u` when a multi-disc playlist is generated.
