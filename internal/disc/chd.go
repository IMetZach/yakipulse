// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lcmps/chdman-go"
)

func expandCHD(path string) ([]Track, error) {
	r, err := chdman.Open(path)
	if err != nil {
		return nil, err
	}
	info := r.Info()
	_ = r.Close()
	switch info.Disc {
	case chdman.DiscDVD:
		return expandCHDDVD(path)
	case chdman.DiscCD:
		return expandCHDCD(path)
	case chdman.DiscGD:
		return expandCHDGD(path)
	default:
		return nil, fmt.Errorf("unsupported CHD disc type %s", info.Disc)
	}
}

func expandCHDDVD(path string) ([]Track, error) {
	dir, err := os.MkdirTemp("", "yp")
	if err != nil {
		return nil, err
	}
	isoPath := filepath.Join(dir, "disc.iso")
	_, err = chdman.ExtractDVD(context.Background(), path, isoPath, chdman.ExtractOptions{Force: true})
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	data, err := os.ReadFile(isoPath)
	os.RemoveAll(dir)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > MaxDecodedBytes {
		return nil, fmt.Errorf("dvd iso exceeds %d bytes", MaxDecodedBytes)
	}
	return []Track{bytesTrack(stem(path)+".iso", data)}, nil
}

func expandCHDCD(path string) ([]Track, error) {
	dir, err := os.MkdirTemp("", "yp")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	cuePath := filepath.Join(dir, "disc.cue")
	_, err = chdman.ExtractCD(context.Background(), path, cuePath, chdman.ExtractCDOptions{
		SplitBin:       true,
		ExtractOptions: chdman.ExtractOptions{Force: true},
	})
	if err != nil {
		return nil, err
	}
	cue, err := ParseCue(cuePath)
	if err != nil {
		return nil, err
	}
	var tracks []Track
	for i, file := range cue.Files {
		binPath, err := cue.Resolve(file.Name)
		if err != nil {
			return nil, err
		}
		data, err := os.ReadFile(binPath)
		if err != nil {
			return nil, err
		}
		name := file.Name
		if name == "" {
			name = fmt.Sprintf("track%02d.bin", i+1)
		}
		tracks = append(tracks, bytesTrack(filepath.Base(name), data))
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("chd cd extract produced no tracks")
	}
	return tracks, nil
}

type gdTrack struct {
	Number int
	Type   string
	Frames int
	Pad    int
	Pregap int
}

func expandCHDGD(path string) ([]Track, error) {
	r, err := chdman.Open(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	info := r.Info()
	tracksMeta, err := parseGDMeta(info.Metadata)
	if err != nil {
		return nil, err
	}
	unit := int(info.UnitBytes)
	if unit <= 0 {
		unit = frameCHD
	}
	var tracks []Track
	frame := 0
	base := stem(path)
	for _, meta := range tracksMeta {
		sector := gdSectorSize(meta.Type)
		payload := make([]byte, 0, meta.Frames*sector)
		buf := make([]byte, unit)
		for i := 0; i < meta.Frames; i++ {
			off := int64(frame+i) * int64(unit)
			n, err := r.ReadAt(buf, off)
			if err != nil && err != io.EOF {
				return nil, err
			}
			if n < sector {
				return nil, fmt.Errorf("gd-rom track %d frame %d is short", meta.Number, i)
			}
			chunk := append([]byte(nil), buf[:sector]...)
			if strings.EqualFold(meta.Type, "AUDIO") {
				swapAudio(chunk)
			}
			payload = append(payload, chunk...)
		}
		stored := meta.Frames
		if rem := stored % 4; rem != 0 {
			stored += 4 - rem
		}
		frame += stored
		name := fmt.Sprintf("%s-track%02d.bin", base, meta.Number)
		tracks = append(tracks, bytesTrack(name, payload))
	}
	return tracks, nil
}

func parseGDMeta(meta []chdman.MetadataInfo) ([]gdTrack, error) {
	var tracks []gdTrack
	for _, entry := range meta {
		tag := strings.TrimSpace(entry.Tag)
		if tag != "CHGD" && tag != "CHGT" {
			continue
		}
		fields := map[string]string{}
		for _, part := range strings.Fields(strings.TrimRight(string(entry.Data), "\x00")) {
			k, v, ok := strings.Cut(part, ":")
			if ok {
				fields[strings.ToUpper(k)] = v
			}
		}
		tr := gdTrack{Type: fields["TYPE"]}
		tr.Number, _ = strconv.Atoi(fields["TRACK"])
		tr.Frames, _ = strconv.Atoi(fields["FRAMES"])
		tr.Pad, _ = strconv.Atoi(fields["PAD"])
		tr.Pregap, _ = strconv.Atoi(fields["PREGAP"])
		if tr.Number == 0 || tr.Frames <= 0 {
			return nil, fmt.Errorf("gd-rom track metadata is incomplete")
		}
		tracks = append(tracks, tr)
	}
	if len(tracks) == 0 {
		return nil, fmt.Errorf("gd-rom CHD has no CHGD tracks")
	}
	return tracks, nil
}

func gdSectorSize(kind string) int {
	switch strings.ToUpper(kind) {
	case "MODE1", "MODE2_FORM1":
		return 2048
	case "MODE2_FORM2":
		return 2324
	case "MODE2", "MODE2_FORM_MIX":
		return 2336
	default:
		return 2352
	}
}

func swapAudio(sector []byte) {
	for i := 0; i+1 < len(sector); i += 2 {
		sector[i], sector[i+1] = sector[i+1], sector[i]
	}
}

// GDTrackSpec describes one track stored in a synthetic GD-ROM CHD.
type GDTrackSpec struct {
	Type       string
	SectorSize int
	Data       []byte
	Pad        int
}

// WriteGDCHD writes an uncompressed GD-ROM CHD v5 from track payloads.
// Each track is stored as 2448-byte frames with the sector bytes first.
// Audio payloads are little-endian, matching GDI dumps; the writer stores
// them big-endian as CHD requires.
func WriteGDCHD(path string, tracks []GDTrackSpec) error {
	if len(tracks) == 0 {
		return fmt.Errorf("gd-rom CHD needs at least one track")
	}
	const hunk = frameCHD * 8
	var logical []byte
	var meta [][]byte
	for i, tr := range tracks {
		sector := tr.SectorSize
		if sector <= 0 {
			sector = gdSectorSize(tr.Type)
		}
		if sector > 2352 {
			return fmt.Errorf("track sector size %d is too large", sector)
		}
		if len(tr.Data)%sector != 0 {
			return fmt.Errorf("track %d size %d is not a multiple of %d", i+1, len(tr.Data), sector)
		}
		frames := len(tr.Data) / sector
		payload := append([]byte(nil), tr.Data...)
		if strings.EqualFold(tr.Type, "AUDIO") {
			swapAudio(payload)
		}
		for f := 0; f < frames; f++ {
			frame := make([]byte, frameCHD)
			copy(frame, payload[f*sector:(f+1)*sector])
			logical = append(logical, frame...)
		}
		stored := frames
		if rem := stored % 4; rem != 0 {
			pad := 4 - rem
			logical = append(logical, make([]byte, pad*frameCHD)...)
		}
		kind := tr.Type
		if kind == "" {
			kind = "MODE1_RAW"
		}
		line := fmt.Sprintf("TRACK:%d TYPE:%s SUBTYPE:NONE FRAMES:%d PAD:%d PREGAP:0 PGTYPE:MODE1 PGSUB:NONE POSTGAP:0", i+1, kind, frames, tr.Pad)
		meta = append(meta, []byte(line))
	}
	return writeUncompressedCHD(path, logical, hunk, frameCHD, "CHGD", meta)
}

func writeUncompressedCHD(path string, logical []byte, hunk, unit int, tag string, meta [][]byte) error {
	if hunk <= 0 {
		hunk = 4096
	}
	n := (len(logical) + hunk - 1) / hunk
	if n == 0 {
		n = 1
	}
	padded := make([]byte, n*hunk)
	copy(padded, logical)

	headerSize := 124
	mapOff := headerSize
	mapBytes := n * 4
	dataOff := mapOff + mapBytes
	if rem := dataOff % hunk; rem != 0 {
		dataOff += hunk - rem
	}
	file := make([]byte, dataOff+len(padded))
	copy(file[0:], "MComprHD")
	binary.BigEndian.PutUint32(file[8:], 124)
	binary.BigEndian.PutUint32(file[12:], 5)
	binary.BigEndian.PutUint64(file[32:], uint64(len(logical)))
	binary.BigEndian.PutUint64(file[40:], uint64(mapOff))
	binary.BigEndian.PutUint32(file[56:], uint32(hunk))
	binary.BigEndian.PutUint32(file[60:], uint32(unit))
	for i := 0; i < n; i++ {
		off := dataOff + i*hunk
		binary.BigEndian.PutUint32(file[mapOff+i*4:], uint32(off/hunk))
		copy(file[off:], padded[i*hunk:(i+1)*hunk])
	}

	metaOff := len(file)
	binary.BigEndian.PutUint64(file[48:], uint64(metaOff))
	var chain []byte
	for i, payload := range meta {
		entry := make([]byte, 16+len(payload))
		copy(entry[0:], tag)
		entry[4] = 1 // checksum flag
		entry[5] = byte(len(payload) >> 16)
		entry[6] = byte(len(payload) >> 8)
		entry[7] = byte(len(payload))
		next := 0
		if i+1 < len(meta) {
			next = metaOff + len(chain) + len(entry)
		}
		binary.BigEndian.PutUint64(entry[8:], uint64(next))
		copy(entry[16:], payload)
		chain = append(chain, entry...)
	}
	file = append(file, chain...)
	return os.WriteFile(path, file, 0o644)
}
