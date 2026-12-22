// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMetZach/yakipulse/internal/hash"
)

func numberedName(name string, n int) string {
	if n <= 0 {
		return name
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	return fmt.Sprintf("%s (%d)%s", stem, n, ext)
}

func uniqueDest(dir, name string, claimed map[string]string, digest string) (string, error) {
	for n := 0; n < 10000; n++ {
		candidate := filepath.Join(dir, numberedName(name, n))
		if owner, ok := claimed[candidate]; ok {
			if owner == digest {
				return candidate, nil
			}
			continue
		}
		if _, err := os.Stat(candidate); err == nil {
			if destAlreadyHas(candidate, digest) {
				claimed[candidate] = digest
				return candidate, nil
			}
			continue
		}
		claimed[candidate] = digest
		return candidate, nil
	}
	return "", fmt.Errorf("could not allocate a unique name for %s in %s", name, dir)
}

func destAlreadyHas(dest, digest string) bool {
	if digest == "" {
		return false
	}
	sum, err := fileSHA1(dest)
	if err == nil && sum == digest {
		return true
	}
	format := archiveFormatOf(dest)
	if format == "" {
		return false
	}
	items, err := hash.HashArchive(dest)
	if err != nil {
		return false
	}
	for _, item := range items {
		if item.Digest.SHA1 == digest || item.Payload.SHA1 == digest {
			return true
		}
	}
	return false
}

func safeBase(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	base := filepath.Base(name)
	if base == "." || base == ".." || base == string(filepath.Separator) || base == "" {
		return "rom"
	}
	return base
}

func stemName(name string) string {
	base := safeBase(name)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	if stem == "" {
		return "rom"
	}
	return stem
}

func insideDir(root, dest string) error {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, destAbs)
	if err != nil {
		return err
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("destination %s is outside output directory %s", dest, root)
	}
	return nil
}

func samePath(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return aa == bb
}
