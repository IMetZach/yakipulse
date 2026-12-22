// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package header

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
	maxArchiveEntries       = 4096
	maxMemberBytes    int64 = 1 << 30
	maxUncompressed   int64 = 4 << 30
	maxRatio                = 200
	ratioFloor              = 1 << 20

	zipFlagEncrypted = 0x1
	zipMethodAES     = 99
)

func detectArchive(prefix []byte) string {
	if isZipMagic(prefix) {
		return "zip"
	}
	if is7zMagic(prefix) {
		return "7z"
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

func auditArchive(archivePath string) ([]Report, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", archivePath)
	}
	prefix := make([]byte, 8)
	n, err := io.ReadFull(f, prefix)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, wrapPath(archivePath, "", err)
	}
	prefix = prefix[:n]
	switch detectArchive(prefix) {
	case "zip":
		return auditZipFile(archivePath, info.Size())
	case "7z":
		return audit7zFile(archivePath, info.Size())
	default:
		return nil, wrapPath(archivePath, "", fmt.Errorf("not a zip or 7z archive"))
	}
}

func auditZipFile(archivePath string, archiveSize int64) ([]Report, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, "", fmt.Errorf("corrupt zip archive: %w", err))
	}
	defer zr.Close()
	if len(zr.File) > maxArchiveEntries {
		return nil, wrapPath(archivePath, "", fmt.Errorf("zip has %d entries, limit is %d", len(zr.File), maxArchiveEntries))
	}
	var (
		out   []Report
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
		data, err := readLimited(rc, maxMemberBytes)
		closeErr := rc.Close()
		if err != nil {
			return nil, wrapPath(archivePath, member, classifyZipReadError(err))
		}
		if closeErr != nil {
			return nil, wrapPath(archivePath, member, classifyZipReadError(closeErr))
		}
		total += int64(len(data))
		if total > maxUncompressed {
			return nil, wrapPath(archivePath, member, fmt.Errorf("zip uncompressed size exceeds %d bytes", maxUncompressed))
		}
		if err := checkRatio(int64(len(data)), archiveSize); err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		if !knownSystemFile(member, peek(data), int64(len(data))) && !looksLikeSNES(data) {
			continue
		}
		rep := AuditBytes(data, member)
		rep.Path = archivePath
		rep.Member = member
		out = append(out, rep)
	}
	return out, nil
}

func checkZipMember(zf *zip.File) error {
	if zf.Flags&zipFlagEncrypted != 0 || zf.Method == zipMethodAES {
		return fmt.Errorf("password-protected zip member")
	}
	if zf.UncompressedSize64 > uint64(maxMemberBytes) {
		return fmt.Errorf("zip member exceeds %d bytes", maxMemberBytes)
	}
	if zf.UncompressedSize64 >= uint64(ratioFloor) && zf.CompressedSize64 > 0 {
		ratio := zf.UncompressedSize64 / zf.CompressedSize64
		if ratio > maxRatio {
			return fmt.Errorf("zip member compression ratio %d exceeds limit %d", ratio, maxRatio)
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

func audit7zFile(archivePath string, archiveSize int64) ([]Report, error) {
	if err := rejectEncrypted7zHeader(archivePath); err != nil {
		return nil, wrapPath(archivePath, "", err)
	}
	r, err := go7z.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, "", classify7zOpenError(err))
	}
	defer r.Close()

	var (
		out   []Report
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
		if count > maxArchiveEntries {
			return nil, wrapPath(archivePath, "", fmt.Errorf("7z has more than %d entries", maxArchiveEntries))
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
		data, err := readLimited(r, maxMemberBytes)
		if err != nil {
			return nil, wrapPath(archivePath, member, classify7zReadError(err))
		}
		total += int64(len(data))
		if total > maxUncompressed {
			return nil, wrapPath(archivePath, member, fmt.Errorf("7z uncompressed size exceeds %d bytes", maxUncompressed))
		}
		if err := checkRatio(total, archiveSize); err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		if !knownSystemFile(member, peek(data), int64(len(data))) && !looksLikeSNES(data) {
			continue
		}
		rep := AuditBytes(data, member)
		rep.Path = archivePath
		rep.Member = member
		out = append(out, rep)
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

func checkRatio(uncompressed, compressed int64) error {
	if uncompressed < ratioFloor || compressed <= 0 {
		return nil
	}
	ratio := uncompressed / compressed
	if ratio > maxRatio {
		return fmt.Errorf("archive compression ratio %d exceeds limit %d", ratio, maxRatio)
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
