// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"crypto/sha1"
	"encoding/binary"
	"fmt"
	"io"
	"os"

	"github.com/bodgit/rvz"
)

func expandRVZ(path string) ([]Track, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	r, err := rvz.NewReader(f)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	size := r.Size()
	if size <= 0 || size > MaxDecodedBytes {
		return nil, fmt.Errorf("rvz decoded size %d is invalid", size)
	}
	name := stem(path) + ".iso"
	return []Track{{
		Name: name,
		Size: size,
		Open: func() (io.ReadCloser, error) {
			file, err := os.Open(path)
			if err != nil {
				return nil, err
			}
			rd, err := rvz.NewReader(file)
			if err != nil {
				file.Close()
				return nil, err
			}
			return &fileReader{r: rd, c: file}, nil
		},
	}}, nil
}

type fileReader struct {
	r io.Reader
	c io.Closer
}

func (f *fileReader) Read(p []byte) (int, error) { return f.r.Read(p) }
func (f *fileReader) Close() error               { return f.c.Close() }

// WriteRVZ writes an uncompressed GameCube RVZ of iso. The layout follows
// the public WIA/RVZ description: header, disc struct, one raw-data entry,
// and uncompressed groups. Tests use this for synthetic fixtures.
func WriteRVZ(path string, iso []byte) error {
	if len(iso) < 0x80 {
		padded := make([]byte, 0x80)
		copy(padded, iso)
		iso = padded
	}
	const chunk = 32768
	nGroups := (len(iso) + chunk - 1) / chunk
	raw := make([]byte, 24)
	binary.BigEndian.PutUint64(raw[0:], 0x80)
	binary.BigEndian.PutUint64(raw[8:], uint64(len(iso)-0x80))
	binary.BigEndian.PutUint32(raw[16:], 0)
	binary.BigEndian.PutUint32(raw[20:], uint32(nGroups))

	rawOff := uint64(0x48 + 0xDC)
	groupOff := rawOff + uint64(len(raw))
	groups := make([]byte, nGroups*12)

	buf := make([]byte, groupOff+uint64(len(groups)))
	binary.BigEndian.PutUint32(buf[0:], 0x52565a01)
	binary.BigEndian.PutUint32(buf[4:], 0x01000000)
	binary.BigEndian.PutUint32(buf[8:], 0x00030000)
	binary.BigEndian.PutUint32(buf[12:], 0xDC)
	copy(buf[rawOff:], raw)
	copy(buf[groupOff:], groups)

	dataStart := len(buf)
	if dataStart%4 != 0 {
		buf = append(buf, make([]byte, 4-dataStart%4)...)
		dataStart = len(buf)
	}
	pos := dataStart
	for i := 0; i < nGroups; i++ {
		start := i * chunk
		end := start + chunk
		if end > len(iso) {
			end = len(iso)
		}
		chunkData := iso[start:end]
		binary.BigEndian.PutUint32(buf[int(groupOff)+i*12:], uint32(pos/4))
		binary.BigEndian.PutUint32(buf[int(groupOff)+i*12+4:], uint32(len(chunkData)))
		buf = append(buf, chunkData...)
		pos += len(chunkData)
		for pos%4 != 0 {
			buf = append(buf, 0)
			pos++
		}
	}

	disc := buf[0x48 : 0x48+0xDC]
	binary.BigEndian.PutUint32(disc[0:], 1)
	binary.BigEndian.PutUint32(disc[4:], 0)
	binary.BigEndian.PutUint32(disc[12:], chunk)
	copy(disc[16:], iso[:0x80])
	binary.BigEndian.PutUint32(disc[0x94:], 0x30)
	empty := sha1.Sum(nil)
	copy(disc[0xA0:], empty[:])
	binary.BigEndian.PutUint32(disc[0xB4:], 1)
	binary.BigEndian.PutUint64(disc[0xB8:], rawOff)
	binary.BigEndian.PutUint32(disc[0xC0:], uint32(len(raw)))
	binary.BigEndian.PutUint32(disc[0xC4:], uint32(nGroups))
	binary.BigEndian.PutUint64(disc[0xC8:], groupOff)
	binary.BigEndian.PutUint32(disc[0xD0:], uint32(len(groups)))

	discHash := sha1.Sum(disc)
	copy(buf[16:], discHash[:])
	binary.BigEndian.PutUint64(buf[0x24:], uint64(len(iso)))
	binary.BigEndian.PutUint64(buf[0x2C:], uint64(len(buf)))
	headHash := sha1.Sum(buf[:0x34])
	copy(buf[0x34:], headHash[:])
	return os.WriteFile(path, buf, 0o644)
}
