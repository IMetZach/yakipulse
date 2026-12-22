// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package disc

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

const csoHeaderSize = 24

type csoFile struct {
	size      int64
	blockSize int
	align     uint8
	offsets   []uint32
}

func expandCSO(path string) ([]Track, error) {
	c, err := openCSO(path)
	if err != nil {
		return nil, err
	}
	name := stem(path) + ".iso"
	return []Track{{
		Name: name,
		Size: c.size,
		Open: func() (io.ReadCloser, error) {
			return openCSOReader(path)
		},
	}}, nil
}

func openCSO(path string) (*csoFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	hdr := make([]byte, csoHeaderSize)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return nil, fmt.Errorf("cso header: %w", err)
	}
	if string(hdr[:4]) != "CISO" {
		return nil, fmt.Errorf("not a CSO image")
	}
	size := int64(binary.LittleEndian.Uint64(hdr[8:16]))
	block := int(binary.LittleEndian.Uint32(hdr[16:20]))
	align := hdr[21]
	if block <= 0 || block > 1<<20 {
		return nil, fmt.Errorf("cso block size %d is invalid", block)
	}
	if size <= 0 || size > MaxDecodedBytes {
		return nil, fmt.Errorf("cso decoded size %d is invalid", size)
	}
	nblocks := int((size + int64(block) - 1) / int64(block))
	raw := make([]byte, (nblocks+1)*4)
	if _, err := io.ReadFull(f, raw); err != nil {
		return nil, fmt.Errorf("cso index: %w", err)
	}
	offsets := make([]uint32, nblocks+1)
	for i := range offsets {
		offsets[i] = binary.LittleEndian.Uint32(raw[i*4:])
	}
	return &csoFile{size: size, blockSize: block, align: align, offsets: offsets}, nil
}

type csoReader struct {
	c     *csoFile
	f     *os.File
	block int
	buf   []byte
	pos   int64
}

func openCSOReader(path string) (io.ReadCloser, error) {
	c, err := openCSO(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &csoReader{c: c, f: f, block: -1}, nil
}

func (r *csoReader) Close() error { return r.f.Close() }

func (r *csoReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	written := 0
	for written < len(p) {
		if r.pos >= r.c.size {
			if written == 0 {
				return 0, io.EOF
			}
			return written, nil
		}
		block := int(r.pos / int64(r.c.blockSize))
		off := int(r.pos % int64(r.c.blockSize))
		if block != r.block || r.buf == nil {
			buf, err := r.c.readBlock(r.f, block)
			if err != nil {
				if written > 0 {
					return written, nil
				}
				return 0, err
			}
			r.buf = buf
			r.block = block
		}
		if off >= len(r.buf) {
			if written > 0 {
				return written, nil
			}
			return 0, io.ErrUnexpectedEOF
		}
		n := copy(p[written:], r.buf[off:])
		if n == 0 {
			if written > 0 {
				return written, nil
			}
			return 0, io.ErrUnexpectedEOF
		}
		written += n
		r.pos += int64(n)
	}
	return written, nil
}

func (c *csoFile) readBlock(f *os.File, index int) ([]byte, error) {
	if index < 0 || index >= len(c.offsets)-1 {
		return nil, fmt.Errorf("cso block %d out of range", index)
	}
	plain := c.offsets[index]&0x80000000 != 0
	start := int64(c.offsets[index]&0x7fffffff) << c.align
	var end int64
	if plain {
		end = start + int64(c.blockSize)
	} else {
		end = int64(c.offsets[index+1]&0x7fffffff) << c.align
	}
	if end < start {
		return nil, fmt.Errorf("cso block %d has a negative span", index)
	}
	raw := make([]byte, end-start)
	if _, err := f.ReadAt(raw, start); err != nil && err != io.EOF {
		return nil, err
	}
	want := c.blockSize
	remain := c.size - int64(index)*int64(c.blockSize)
	if remain < int64(want) {
		want = int(remain)
	}
	if plain {
		if len(raw) > want {
			raw = raw[:want]
		}
		return raw, nil
	}
	out, err := inflateCSO(raw, c.blockSize)
	if err != nil {
		return nil, fmt.Errorf("cso block %d: %w", index, err)
	}
	if len(out) > want {
		out = out[:want]
	}
	return out, nil
}

func inflateCSO(raw []byte, block int) ([]byte, error) {
	if out, err := inflateFlate(raw, block); err == nil {
		return out, nil
	}
	zr, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	out, err := io.ReadAll(io.LimitReader(zr, int64(block)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > block {
		return nil, fmt.Errorf("zlib block larger than %d", block)
	}
	return out, nil
}

func inflateFlate(raw []byte, block int) ([]byte, error) {
	fr := flate.NewReader(bytes.NewReader(raw))
	defer fr.Close()
	out, err := io.ReadAll(io.LimitReader(fr, int64(block)+1))
	if err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty deflate block")
	}
	if len(out) > block {
		return nil, fmt.Errorf("deflate block larger than %d", block)
	}
	return out, nil
}

// WriteCSO writes a CSO v1 image of iso. Each block is stored with raw
// deflate. Tests use this to build synthetic fixtures.
func WriteCSO(path string, iso []byte) error {
	const block = 2048
	nblocks := (len(iso) + block - 1) / block
	if nblocks == 0 {
		nblocks = 1
	}
	type packed struct {
		plain bool
		data  []byte
	}
	blocks := make([]packed, nblocks)
	for i := 0; i < nblocks; i++ {
		start := i * block
		end := start + block
		if end > len(iso) {
			end = len(iso)
		}
		chunk := make([]byte, block)
		copy(chunk, iso[start:end])
		var buf bytes.Buffer
		w, err := flate.NewWriter(&buf, flate.BestSpeed)
		if err != nil {
			return err
		}
		if _, err := w.Write(chunk); err != nil {
			return err
		}
		if err := w.Close(); err != nil {
			return err
		}
		if buf.Len() >= block {
			blocks[i] = packed{plain: true, data: chunk}
		} else {
			blocks[i] = packed{data: buf.Bytes()}
		}
	}
	indexBytes := (nblocks + 1) * 4
	offset := csoHeaderSize + indexBytes
	index := make([]uint32, nblocks+1)
	var body bytes.Buffer
	for i, blk := range blocks {
		index[i] = uint32(offset)
		if blk.plain {
			index[i] |= 0x80000000
		}
		body.Write(blk.data)
		offset += len(blk.data)
	}
	index[nblocks] = uint32(offset)

	var out bytes.Buffer
	hdr := make([]byte, csoHeaderSize)
	copy(hdr, "CISO")
	binary.LittleEndian.PutUint32(hdr[4:], csoHeaderSize)
	binary.LittleEndian.PutUint64(hdr[8:], uint64(len(iso)))
	binary.LittleEndian.PutUint32(hdr[16:], block)
	hdr[20] = 1
	out.Write(hdr)
	for _, v := range index {
		var b [4]byte
		binary.LittleEndian.PutUint32(b[:], v)
		out.Write(b[:])
	}
	out.Write(body.Bytes())
	return os.WriteFile(path, out.Bytes(), 0o644)
}

func stem(path string) string {
	base := filepathBase(path)
	ext := filepathExt(base)
	name := base[:len(base)-len(ext)]
	if name == "" {
		return "disc"
	}
	return name
}

func filepathBase(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			return path[i+1:]
		}
	}
	return path
}

func filepathExt(name string) string {
	for i := len(name) - 1; i >= 0 && name[i] != '/' && name[i] != '\\'; i-- {
		if name[i] == '.' {
			return name[i:]
		}
	}
	return ""
}
