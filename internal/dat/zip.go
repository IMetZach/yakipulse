// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path"
	"strings"
)

func parseZipFile(f *os.File, zipPath string, size int64) ([]*Datafile, error) {
	zr, err := zip.NewReader(f, size)
	if err != nil {
		return nil, wrapPath(zipPath, "", fmt.Errorf("zip: %w", err))
	}
	return readZip(zr, zipPath)
}

func parseZipBytes(data []byte, zipPath string) ([]*Datafile, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, wrapPath(zipPath, "", fmt.Errorf("zip: %w", err))
	}
	return readZip(zr, zipPath)
}

func readZip(zr *zip.Reader, zipPath string) ([]*Datafile, error) {
	if len(zr.File) > MaxZipEntries {
		return nil, wrapPath(zipPath, "", fmt.Errorf("zip has %d entries, limit is %d", len(zr.File), MaxZipEntries))
	}
	var (
		out   []*Datafile
		total int64
	)
	for _, zf := range zr.File {
		if zf.FileInfo().IsDir() {
			continue
		}
		member, err := safeZipName(zf.Name)
		if err != nil {
			return nil, wrapPath(zipPath, zf.Name, err)
		}
		if !looksLikeDATName(member) && !strings.HasSuffix(strings.ToLower(member), ".dat") && !strings.HasSuffix(strings.ToLower(member), ".xml") {
			continue
		}
		if strings.HasSuffix(strings.ToLower(member), ".zip") {
			continue
		}
		if err := checkZipEntry(zf); err != nil {
			return nil, wrapPath(zipPath, member, err)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, wrapPath(zipPath, member, err)
		}
		data, err := readLimited(rc, MaxZipEntryBytes)
		closeErr := rc.Close()
		if err != nil {
			return nil, wrapPath(zipPath, member, err)
		}
		if closeErr != nil {
			return nil, wrapPath(zipPath, member, closeErr)
		}
		total += int64(len(data))
		if total > MaxZipUncompressed {
			return nil, wrapPath(zipPath, member, fmt.Errorf("zip uncompressed size exceeds %d bytes", MaxZipUncompressed))
		}
		if Detect(data) == FormatZip {
			return nil, wrapPath(zipPath, member, fmt.Errorf("nested zip archives are not supported"))
		}
		if Detect(data) == "" {
			continue
		}
		files, err := parseBytes(data, zipPath, member)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	if len(out) == 0 {
		return nil, wrapPath(zipPath, "", fmt.Errorf("zip contains no DAT files"))
	}
	return out, nil
}

func checkZipEntry(zf *zip.File) error {
	if zf.UncompressedSize64 > uint64(MaxZipEntryBytes) {
		return fmt.Errorf("zip member exceeds %d bytes", MaxZipEntryBytes)
	}
	if zf.UncompressedSize64 >= uint64(zipRatioFloor) && zf.CompressedSize64 > 0 {
		ratio := zf.UncompressedSize64 / zf.CompressedSize64
		if ratio > MaxZipRatio {
			return fmt.Errorf("zip member compression ratio %d exceeds limit %d", ratio, MaxZipRatio)
		}
	}
	return nil
}

func safeZipName(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" {
		return "", fmt.Errorf("empty zip member name")
	}
	if strings.HasPrefix(name, "/") || strings.Contains(name, ":") {
		return "", fmt.Errorf("unsafe zip member path %q", name)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("unsafe zip member path %q", name)
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return "", fmt.Errorf("unsafe zip member path %q", name)
		}
	}
	return clean, nil
}
