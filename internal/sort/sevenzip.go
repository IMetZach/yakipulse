// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package sort

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"os"
	"unicode/utf16"
)

// write7z writes a store-only 7z archive. Member bytes are stored unchanged.
// The existing go7z reader can open the result.
func write7z(path string, members []archiveMember) error {
	if len(members) == 0 {
		return fmt.Errorf("7z archive needs at least one member")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	headerPlaceholder := make([]byte, 32)
	if _, err := f.Write(headerPlaceholder); err != nil {
		return err
	}

	var packed uint64
	sizes := make([]uint64, len(members))
	for i, member := range members {
		n, err := f.Write(member.Data)
		if err != nil {
			return err
		}
		sizes[i] = uint64(n)
		packed += uint64(n)
	}

	header := encode7zHeader(members, sizes)
	if _, err := f.Write(header); err != nil {
		return err
	}

	start := make([]byte, 20)
	binary.LittleEndian.PutUint64(start[0:], packed)
	binary.LittleEndian.PutUint64(start[8:], uint64(len(header)))
	binary.LittleEndian.PutUint32(start[16:], crc32.ChecksumIEEE(header))

	sig := make([]byte, 32)
	copy(sig[0:], []byte{0x37, 0x7a, 0xbc, 0xaf, 0x27, 0x1c})
	sig[6] = 0
	sig[7] = 4
	binary.LittleEndian.PutUint32(sig[8:], crc32.ChecksumIEEE(start))
	copy(sig[12:], start)
	if _, err := f.WriteAt(sig, 0); err != nil {
		return err
	}
	return f.Close()
}

func encode7zHeader(members []archiveMember, sizes []uint64) []byte {
	var b []byte
	b = append(b, 0x01) // kHeader
	b = append(b, 0x04) // kMainStreamsInfo
	b = append(b, 0x06) // kPackInfo
	b = append7zNumber(b, 0)
	b = append7zNumber(b, uint64(len(members)))
	b = append(b, 0x09) // kSize
	for _, size := range sizes {
		b = append7zNumber(b, size)
	}
	b = append(b, 0x00) // kEnd pack
	b = append(b, 0x07) // kUnpackInfo
	b = append(b, 0x0b) // kFolder
	b = append7zNumber(b, uint64(len(members)))
	b = append(b, 0x00) // folders inline
	for range members {
		b = append(b, 0x01) // one coder
		b = append(b, 0x01) // codec id size 1
		b = append(b, 0x00) // Copy
	}
	b = append(b, 0x0c) // kCodersUnpackSize
	for _, size := range sizes {
		b = append7zNumber(b, size)
	}
	b = append(b, 0x0a) // kCRC
	b = append(b, 0x01) // all digests defined
	for _, member := range members {
		var crc [4]byte
		binary.LittleEndian.PutUint32(crc[:], crc32.ChecksumIEEE(member.Data))
		b = append(b, crc[:]...)
	}
	b = append(b, 0x00) // kEnd unpack
	b = append(b, 0x00) // kEnd streams

	b = append(b, 0x05) // kFilesInfo
	b = append7zNumber(b, uint64(len(members)))
	names := encode7zNames(members)
	b = append(b, 0x11) // kName
	b = append7zNumber(b, uint64(len(names)+1))
	b = append(b, 0x00) // names inline
	b = append(b, names...)
	b = append(b, 0x00) // kEnd files
	b = append(b, 0x00) // kEnd header
	return b
}

func encode7zNames(members []archiveMember) []byte {
	var b []byte
	for _, member := range members {
		encoded := utf16.Encode([]rune(member.Name))
		for _, u := range encoded {
			var pair [2]byte
			binary.LittleEndian.PutUint16(pair[:], u)
			b = append(b, pair[:]...)
		}
		b = append(b, 0, 0)
	}
	return b
}

func append7zNumber(buf []byte, value uint64) []byte {
	var first byte
	mask := byte(0x80)
	var extra []byte
	for i := 0; i < 8; i++ {
		if value < (uint64(1) << (7 * (i + 1))) {
			first |= byte(value >> (8 * i))
			buf = append(buf, first)
			return append(buf, extra...)
		}
		first |= mask
		extra = append(extra, byte(value>>(8*i)))
		mask >>= 1
	}
	buf = append(buf, first)
	var rest [8]byte
	binary.LittleEndian.PutUint64(rest[:], value)
	return append(buf, rest[:]...)
}
