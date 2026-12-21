// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package hash

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"github.com/IMetZach/yakipulse/internal/go7z"
	"github.com/IMetZach/yakipulse/internal/go7z/headers"
)

const (
	// MaxArchiveEntries is the largest number of members accepted in one archive.
	MaxArchiveEntries = 4096
	// MaxMemberBytes is the largest uncompressed member accepted.
	MaxMemberBytes int64 = 1 << 30
	// MaxUncompressed is the total uncompressed size accepted from one archive.
	MaxUncompressed int64 = 4 << 30
	// MaxRatio is the uncompressed/compressed ratio treated as an archive bomb
	// once the uncompressed size is larger than ratioFloor.
	MaxRatio   = 200
	ratioFloor = 1 << 20

	zipFlagEncrypted = 0x1
	zipMethodAES     = 99
)

// Format is an archive container kind.
type Format string

const (
	FormatZip Format = "zip"
	Format7z  Format = "7z"
)

// DetectArchive reports zip or 7z from magic bytes. An empty format means
// the bytes are not a supported archive.
func DetectArchive(prefix []byte) Format {
	if isZipMagic(prefix) {
		return FormatZip
	}
	if is7zMagic(prefix) {
		return Format7z
	}
	return ""
}

func isZipMagic(data []byte) bool {
	if len(data) < 4 {
		return false
	}
	return data[0] == 'P' && data[1] == 'K' &&
		(data[2] == 3 || data[2] == 5 || data[2] == 7) &&
		(data[3] == 4 || data[3] == 6 || data[3] == 8)
}

func is7zMagic(data []byte) bool {
	return len(data) >= 6 &&
		data[0] == 0x37 && data[1] == 0x7a &&
		data[2] == 0xbc && data[3] == 0xaf &&
		data[4] == 0x27 && data[5] == 0x1c
}

// HashArchive opens path as a zip or 7z archive and hashes every regular
// member. Nested archives are hashed as opaque files and not unpacked.
func HashArchive(path string) ([]Item, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	prefix := make([]byte, 8)
	n, err := io.ReadFull(f, prefix)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, wrapPath(path, "", err)
	}
	prefix = prefix[:n]
	switch DetectArchive(prefix) {
	case FormatZip:
		return hashZipFile(path, info.Size())
	case Format7z:
		return hash7zFile(path, info.Size())
	default:
		return nil, wrapPath(path, "", fmt.Errorf("not a zip or 7z archive"))
	}
}

func hashZipFile(archivePath string, archiveSize int64) ([]Item, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, "", fmt.Errorf("corrupt zip archive: %w", err))
	}
	defer zr.Close()
	if len(zr.File) > MaxArchiveEntries {
		return nil, wrapPath(archivePath, "", fmt.Errorf("zip has %d entries, limit is %d", len(zr.File), MaxArchiveEntries))
	}
	var (
		out   []Item
		total int64
	)
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		member, err := safeMemberName(zf.Name)
		if err != nil {
			return nil, wrapPath(archivePath, zf.Name, err)
		}
		if err := checkZipMember(zf); err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, wrapPath(archivePath, member, classifyZipOpenError(err))
		}
		item, err := hashLimitedMember(rc, member, int64(zf.UncompressedSize64), MaxMemberBytes)
		closeErr := rc.Close()
		if err != nil {
			return nil, wrapPath(archivePath, member, classifyZipReadError(err))
		}
		if closeErr != nil {
			return nil, wrapPath(archivePath, member, classifyZipReadError(closeErr))
		}
		total += item.Digest.Size
		if total > MaxUncompressed {
			return nil, wrapPath(archivePath, member, fmt.Errorf("zip uncompressed size exceeds %d bytes", MaxUncompressed))
		}
		if err := checkRatio(item.Digest.Size, archiveSize); err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		item.Path = archivePath
		item.Member = member
		out = append(out, item)
	}
	return out, nil
}

func checkZipMember(zf *zip.File) error {
	if zf.Flags&zipFlagEncrypted != 0 || zf.Method == zipMethodAES {
		return fmt.Errorf("password-protected zip member")
	}
	if zf.UncompressedSize64 > uint64(MaxMemberBytes) {
		return fmt.Errorf("zip member exceeds %d bytes", MaxMemberBytes)
	}
	if zf.UncompressedSize64 >= uint64(ratioFloor) && zf.CompressedSize64 > 0 {
		ratio := zf.UncompressedSize64 / zf.CompressedSize64
		if ratio > MaxRatio {
			return fmt.Errorf("zip member compression ratio %d exceeds limit %d", ratio, MaxRatio)
		}
	}
	return nil
}

func classifyZipOpenError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") || strings.Contains(msg, "unsupported compression") {
		return fmt.Errorf("password-protected zip member: %w", err)
	}
	return fmt.Errorf("corrupt zip member: %w", err)
}

func classifyZipReadError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") || strings.Contains(msg, "not a valid zip") {
		return fmt.Errorf("password-protected or corrupt zip member: %w", err)
	}
	return fmt.Errorf("corrupt zip member: %w", err)
}

func hash7zFile(archivePath string, archiveSize int64) ([]Item, error) {
	if err := rejectEncrypted7zHeader(archivePath); err != nil {
		return nil, wrapPath(archivePath, "", err)
	}
	r, err := go7z.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, "", classify7zOpenError(err))
	}
	defer r.Close()

	var (
		out   []Item
		total int64
		count int
	)
	for {
		hdr, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wrapPath(archivePath, "", classify7zOpenError(err))
		}
		count++
		if count > MaxArchiveEntries {
			return nil, wrapPath(archivePath, "", fmt.Errorf("7z has more than %d entries", MaxArchiveEntries))
		}
		if hdr.IsAntiFile {
			continue
		}
		if hdr.IsEmptyStream && !hdr.IsEmptyFile {
			continue
		}
		member, err := safeMemberName(hdr.Name)
		if err != nil {
			return nil, wrapPath(archivePath, hdr.Name, err)
		}
		item, err := hashLimitedMember(r, member, -1, MaxMemberBytes)
		if err != nil {
			return nil, wrapPath(archivePath, member, classify7zReadError(err))
		}
		total += item.Digest.Size
		if total > MaxUncompressed {
			return nil, wrapPath(archivePath, member, fmt.Errorf("7z uncompressed size exceeds %d bytes", MaxUncompressed))
		}
		if err := checkRatio(total, archiveSize); err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		item.Path = archivePath
		item.Member = member
		out = append(out, item)
	}
	return out, nil
}

func rejectEncrypted7zHeader(archivePath string) error {
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	sig, err := headers.ReadSignatureHeader(f)
	if err != nil {
		return classify7zOpenError(err)
	}
	if sig.StartHeader.NextHeaderSize <= 0 {
		return nil
	}
	if sig.StartHeader.NextHeaderSize > 16<<20 {
		return fmt.Errorf("7z header exceeds %d bytes", 16<<20)
	}
	off := int64(headers.SignatureHeaderSize) + sig.StartHeader.NextHeaderOffset
	if off < 0 || off+sig.StartHeader.NextHeaderSize > info.Size() {
		return fmt.Errorf("corrupt 7z archive: header is outside the file")
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, sig.StartHeader.NextHeaderSize)
	if _, err := io.ReadFull(f, buf); err != nil {
		return fmt.Errorf("corrupt 7z archive: %w", err)
	}
	if contains7zAES(buf) {
		return fmt.Errorf("password-protected 7z archive")
	}
	return nil
}

func contains7zAES(data []byte) bool {
	// 7zAES coder id is 06 F1 07 01.
	for i := 0; i+3 < len(data); i++ {
		if data[i] == 0x06 && data[i+1] == 0xf1 && data[i+2] == 0x07 && data[i+3] == 0x01 {
			return true
		}
	}
	return false
}

func classify7zOpenError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") || strings.Contains(msg, "unexpected property"):
		return fmt.Errorf("password-protected 7z archive: %w", err)
	default:
		return fmt.Errorf("corrupt 7z archive: %w", err)
	}
}

func classify7zReadError(err error) error {
	if err == nil {
		return nil
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "password") || strings.Contains(msg, "encrypt") || strings.Contains(msg, "unexpected chunk") || strings.Contains(msg, "lzma") {
		return fmt.Errorf("password-protected or corrupt 7z member: %w", err)
	}
	return fmt.Errorf("corrupt 7z member: %w", err)
}

func hashLimitedMember(r io.Reader, name string, sizeHint, max int64) (Item, error) {
	if sizeHint < 0 {
		data, err := readLimited(r, max)
		if err != nil {
			return Item{}, err
		}
		return HashBytes(data, name), nil
	}
	limited := &limitedReader{r: r, remain: max + 1}
	item, err := hashReader(limited, name, sizeHint)
	if err != nil {
		return Item{}, err
	}
	if item.Digest.Size > max {
		return Item{}, fmt.Errorf("archive member exceeds %d bytes", max)
	}
	return item, nil
}

func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("archive member exceeds %d bytes", max)
	}
	return data, nil
}

type limitedReader struct {
	r      io.Reader
	remain int64
}

func (l *limitedReader) Read(p []byte) (int, error) {
	if l.remain <= 0 {
		return 0, fmt.Errorf("archive member exceeds size limit")
	}
	if int64(len(p)) > l.remain {
		p = p[:l.remain]
	}
	n, err := l.r.Read(p)
	l.remain -= int64(n)
	return n, err
}

func checkRatio(uncompressed, compressed int64) error {
	if uncompressed < ratioFloor || compressed <= 0 {
		return nil
	}
	ratio := uncompressed / compressed
	if ratio > MaxRatio {
		return fmt.Errorf("archive compression ratio %d exceeds limit %d", ratio, MaxRatio)
	}
	return nil
}

func safeMemberName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" {
		return "", fmt.Errorf("empty archive member name")
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("unsafe archive member path %q", name)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("unsafe archive member path %q", name)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe archive member path %q", name)
		}
	}
	return clean, nil
}
