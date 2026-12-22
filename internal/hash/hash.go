// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

// Package hash walks ROM source trees, hashes regular files, and reads
// .zip and .7z members. Compressed disc images (.chd, .rvz, .cso, .pbp)
// are decoded to raw tracks before hashing. Headered cartridge dumps also
// get a headerless payload hash so dirty or missing headers can still
// match No-Intro DATs. Files and headers are never modified, stripped, or
// rewritten.
package hash

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
)

// Digest is a CRC32, MD5, SHA-1, and size tuple. Hash strings are
// lowercase hex of length 8, 32, and 40.
type Digest struct {
	Size  int64
	CRC32 string
	MD5   string
	SHA1  string
}

// Item is one hashed regular file or archive member.
type Item struct {
	Path    string
	Member  string
	Digest  Digest
	Payload Digest
	Header  Header
}

// DisplayPath is the filesystem path, plus the archive member when present.
func (it Item) DisplayPath() string {
	if it.Member == "" {
		return it.Path
	}
	return it.Path + "!" + it.Member
}

type digestWriter struct {
	crc  hash.Hash32
	md5  hash.Hash
	sha1 hash.Hash
	n    int64
}

func newDigestWriter() *digestWriter {
	return &digestWriter{
		crc:  crc32.NewIEEE(),
		md5:  md5.New(),
		sha1: sha1.New(),
	}
}

func (d *digestWriter) Write(p []byte) (int, error) {
	n := len(p)
	_, _ = d.crc.Write(p)
	_, _ = d.md5.Write(p)
	_, _ = d.sha1.Write(p)
	d.n += int64(n)
	return n, nil
}

func (d *digestWriter) Digest() Digest {
	return Digest{
		Size:  d.n,
		CRC32: fmt.Sprintf("%08x", d.crc.Sum32()),
		MD5:   hex.EncodeToString(d.md5.Sum(nil)),
		SHA1:  hex.EncodeToString(d.sha1.Sum(nil)),
	}
}

// HashBytes hashes data as a named dump. name is used only for header
// detection.
func HashBytes(data []byte, name string) Item {
	item, err := hashReader(bytes.NewReader(data), name, int64(len(data)))
	if err != nil {
		// bytes.Reader never fails.
		panic(err)
	}
	return item
}

// HashReader hashes a decoded stream. name is used only for header detection.
func HashReader(r io.Reader, name string, sizeHint int64) (Item, error) {
	return hashReader(r, name, sizeHint)
}

// HashFile hashes one regular file. Archives are not opened; use HashPath.
func HashFile(path string) (Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return Item{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Item{}, err
	}
	if !info.Mode().IsRegular() {
		return Item{}, fmt.Errorf("%s is not a regular file", path)
	}
	item, err := hashReader(f, path, info.Size())
	if err != nil {
		return Item{}, wrapPath(path, "", err)
	}
	item.Path = path
	return item, nil
}

func hashReader(r io.Reader, name string, sizeHint int64) (Item, error) {
	prefix := make([]byte, headerPeekBytes)
	n, err := io.ReadFull(r, prefix)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return Item{}, err
	}
	prefix = prefix[:n]
	size := sizeHint
	if size < int64(n) {
		size = int64(n)
	}
	hdr := DetectHeader(prefix, size, name)

	full := newDigestWriter()
	payload := newDigestWriter()
	if _, err := full.Write(prefix); err != nil {
		return Item{}, err
	}
	if hdr.Skip < len(prefix) {
		if _, err := payload.Write(prefix[hdr.Skip:]); err != nil {
			return Item{}, err
		}
	}

	buf := make([]byte, 32*1024)
	skipped := len(prefix)
	for {
		nr, readErr := r.Read(buf)
		if nr > 0 {
			chunk := buf[:nr]
			if _, err := full.Write(chunk); err != nil {
				return Item{}, err
			}
			if hdr.Skip <= skipped {
				if _, err := payload.Write(chunk); err != nil {
					return Item{}, err
				}
			} else if hdr.Skip < skipped+nr {
				off := hdr.Skip - skipped
				if _, err := payload.Write(chunk[off:]); err != nil {
					return Item{}, err
				}
			}
			skipped += nr
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return Item{}, readErr
		}
	}

	item := Item{
		Digest: full.Digest(),
		Header: hdr,
	}
	if hdr.Skip == 0 {
		item.Payload = item.Digest
		item.Header = Header{}
	} else {
		item.Payload = payload.Digest()
	}
	return item, nil
}
