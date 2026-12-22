// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/go7z"
	"github.com/IMetZach/yakipulse/internal/hash"
)

type archiveMember struct {
	Name string
	Data []byte
}

func readDump(filePath, member string) ([]byte, error) {
	if member == "" {
		data, err := os.ReadFile(filePath)
		if err != nil {
			return nil, wrapPath(filePath, "", err)
		}
		return data, nil
	}
	return readMember(filePath, member)
}

func readMember(archivePath, member string) ([]byte, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, member, err)
	}
	prefix := make([]byte, 8)
	n, readErr := io.ReadFull(f, prefix)
	f.Close()
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return nil, wrapPath(archivePath, member, readErr)
	}
	switch hash.DetectArchive(prefix[:n]) {
	case hash.FormatZip:
		return readZipMember(archivePath, member)
	case hash.Format7z:
		return read7zMember(archivePath, member)
	default:
		return nil, wrapPath(archivePath, member, fmt.Errorf("not a zip or 7z archive"))
	}
}

func readZipMember(archivePath, member string) ([]byte, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, member, fmt.Errorf("corrupt zip archive: %w", err))
	}
	defer zr.Close()
	if len(zr.File) > hash.MaxArchiveEntries {
		return nil, wrapPath(archivePath, member, fmt.Errorf("zip has %d entries, limit is %d", len(zr.File), hash.MaxArchiveEntries))
	}
	want, err := safeMemberName(member)
	if err != nil {
		return nil, wrapPath(archivePath, member, err)
	}
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		name, err := safeMemberName(zf.Name)
		if err != nil {
			return nil, wrapPath(archivePath, zf.Name, err)
		}
		if name != want {
			continue
		}
		if zf.Flags&0x1 != 0 || zf.Method == 99 {
			return nil, wrapPath(archivePath, member, fmt.Errorf("password-protected zip member"))
		}
		if zf.UncompressedSize64 > uint64(hash.MaxMemberBytes) {
			return nil, wrapPath(archivePath, member, fmt.Errorf("zip member exceeds %d bytes", hash.MaxMemberBytes))
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		data, err := io.ReadAll(io.LimitReader(rc, hash.MaxMemberBytes+1))
		closeErr := rc.Close()
		if err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		if closeErr != nil {
			return nil, wrapPath(archivePath, member, closeErr)
		}
		if int64(len(data)) > hash.MaxMemberBytes {
			return nil, wrapPath(archivePath, member, fmt.Errorf("archive member exceeds %d bytes", hash.MaxMemberBytes))
		}
		return data, nil
	}
	return nil, wrapPath(archivePath, member, fmt.Errorf("archive member not found"))
}

func read7zMember(archivePath, member string) ([]byte, error) {
	want, err := safeMemberName(member)
	if err != nil {
		return nil, wrapPath(archivePath, member, err)
	}
	r, err := go7z.OpenReader(archivePath)
	if err != nil {
		return nil, wrapPath(archivePath, member, err)
	}
	defer r.Close()
	count := 0
	for {
		hdr, err := r.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		count++
		if count > hash.MaxArchiveEntries {
			return nil, wrapPath(archivePath, member, fmt.Errorf("7z has more than %d entries", hash.MaxArchiveEntries))
		}
		if hdr.IsAntiFile || (hdr.IsEmptyStream && !hdr.IsEmptyFile) {
			continue
		}
		name, err := safeMemberName(hdr.Name)
		if err != nil {
			return nil, wrapPath(archivePath, hdr.Name, err)
		}
		if name != want {
			if _, err := io.Copy(io.Discard, io.LimitReader(r, hash.MaxMemberBytes+1)); err != nil {
				return nil, wrapPath(archivePath, name, err)
			}
			continue
		}
		data, err := io.ReadAll(io.LimitReader(r, hash.MaxMemberBytes+1))
		if err != nil {
			return nil, wrapPath(archivePath, member, err)
		}
		if int64(len(data)) > hash.MaxMemberBytes {
			return nil, wrapPath(archivePath, member, fmt.Errorf("archive member exceeds %d bytes", hash.MaxMemberBytes))
		}
		return data, nil
	}
	return nil, wrapPath(archivePath, member, fmt.Errorf("archive member not found"))
}

func writeZip(path string, members []archiveMember) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, member := range members {
		w, err := zw.Create(member.Name)
		if err != nil {
			zw.Close()
			f.Close()
			return err
		}
		if _, err := w.Write(member.Data); err != nil {
			zw.Close()
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func writeArchive(path, format string, members []archiveMember) error {
	switch format {
	case "zip":
		return writeZip(path, members)
	case "7z":
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return write7z(path, members)
	default:
		return fmt.Errorf("unsupported archive format %q", format)
	}
}

func copyFile(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".yakipulse-sort-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, copyErr := io.Copy(tmp, in)
	closeErr := tmp.Close()
	if copyErr != nil {
		os.Remove(tmpName)
		return copyErr
	}
	if closeErr != nil {
		os.Remove(tmpName)
		return closeErr
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Chmod(dest, 0o644)
}

func writeBytes(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".yakipulse-sort-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		os.Remove(tmpName)
		return writeErr
	}
	if closeErr != nil {
		os.Remove(tmpName)
		return closeErr
	}
	if err := os.Rename(tmpName, dest); err != nil {
		os.Remove(tmpName)
		return err
	}
	return os.Chmod(dest, 0o644)
}

func movePath(src, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	if err := copyFile(src, dest); err != nil {
		return err
	}
	return os.Remove(src)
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

func archiveFormatOf(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	prefix := make([]byte, 8)
	n, err := io.ReadFull(f, prefix)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return ""
	}
	return string(hash.DetectArchive(prefix[:n]))
}

func fileSHA1(path string) (string, error) {
	item, err := hash.HashFile(path)
	if err != nil {
		return "", err
	}
	return item.Digest.SHA1, nil
}
