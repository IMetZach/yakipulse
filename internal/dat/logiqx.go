// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

func parseLogiqx(data []byte, path, member string) (*Datafile, error) {
	dec := newXMLDecoder(data)
	df := &Datafile{
		Path:   path,
		Member: member,
		Header: Header{Format: FormatLogiqx},
	}
	seenRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("logiqx xml: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch strings.ToLower(start.Name.Local) {
		case "datafile":
			seenRoot = true
		case "header":
			if err := parseLogiqxHeader(dec, start, &df.Header); err != nil {
				return nil, err
			}
		case "game", "machine":
			game, err := parseLogiqxGame(dec, start)
			if err != nil {
				return nil, err
			}
			df.Games = append(df.Games, game)
		default:
			if err := dec.Skip(); err != nil {
				return nil, fmt.Errorf("logiqx xml: %w", err)
			}
		}
	}
	if !seenRoot {
		return nil, fmt.Errorf("logiqx xml: missing <datafile> root")
	}
	return df, nil
}

func parseLogiqxHeader(dec *xml.Decoder, start xml.StartElement, header *Header) error {
	for {
		tok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("logiqx header: %w", err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			text, err := readChar(dec, t)
			if err != nil {
				return fmt.Errorf("logiqx header: %w", err)
			}
			switch strings.ToLower(t.Name.Local) {
			case "name":
				header.Name = text
			case "description":
				header.Description = text
			case "version", "date":
				if header.Version == "" || strings.EqualFold(t.Name.Local, "version") {
					header.Version = text
				}
			case "author":
				header.Author = text
			case "homepage", "url":
				if header.Homepage == "" {
					header.Homepage = text
				}
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				return nil
			}
		}
	}
}

func parseLogiqxGame(dec *xml.Decoder, start xml.StartElement) (Game, error) {
	kind := KindGame
	if strings.EqualFold(start.Name.Local, "machine") {
		kind = KindMachine
	}
	game := Game{
		Kind:     kind,
		Name:     xmlAttr(start.Attr, "name"),
		CloneOf:  xmlAttr(start.Attr, "cloneof"),
		RomOf:    xmlAttr(start.Attr, "romof"),
		SampleOf: xmlAttr(start.Attr, "sampleof"),
		IsBIOS:   parseBool(xmlAttr(start.Attr, "isbios")),
		IsDevice: parseBool(xmlAttr(start.Attr, "isdevice")),
		Runnable: true,
	}
	if v := xmlAttr(start.Attr, "runnable"); v != "" {
		game.Runnable = parseBool(v)
	}
	for {
		tok, err := dec.Token()
		if err != nil {
			return Game{}, fmt.Errorf("logiqx %s %q: %w", start.Name.Local, game.Name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch strings.ToLower(t.Name.Local) {
			case "description":
				text, err := readChar(dec, t)
				if err != nil {
					return Game{}, err
				}
				game.Description = text
			case "year":
				text, err := readChar(dec, t)
				if err != nil {
					return Game{}, err
				}
				game.Year = text
			case "manufacturer":
				text, err := readChar(dec, t)
				if err != nil {
					return Game{}, err
				}
				game.Manufacturer = text
			case "rom", "disk":
				rom, err := parseXMLROM(t)
				if err != nil {
					return Game{}, fmt.Errorf("logiqx %s %q: %w", start.Name.Local, game.Name, err)
				}
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
				game.ROMs = append(game.ROMs, rom)
			case "release":
				game.Releases = append(game.Releases, Release{
					Name:     xmlAttr(t.Attr, "name"),
					Region:   xmlAttr(t.Attr, "region"),
					Language: xmlAttr(t.Attr, "language"),
					Date:     xmlAttr(t.Attr, "date"),
					Default:  parseBool(xmlAttr(t.Attr, "default")),
				})
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
			case "device_ref":
				if name := xmlAttr(t.Attr, "name"); name != "" {
					game.DeviceRefs = append(game.DeviceRefs, name)
				}
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
			default:
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				if game.Name == "" {
					return Game{}, fmt.Errorf("logiqx %s is missing name", start.Name.Local)
				}
				return game, nil
			}
		}
	}
}

func parseXMLROM(start xml.StartElement) (ROM, error) {
	rom := ROM{
		Name:   xmlAttr(start.Attr, "name"),
		Merge:  xmlAttr(start.Attr, "merge"),
		Disk:   strings.EqualFold(start.Name.Local, "disk"),
		Status: StatusGood,
	}
	size, err := parseSize(xmlAttr(start.Attr, "size"))
	if err != nil {
		return ROM{}, err
	}
	rom.Size = size
	if err := applyROMHashes(&rom, xmlAttr(start.Attr, "crc"), xmlAttr(start.Attr, "md5"), xmlAttr(start.Attr, "sha1")); err != nil {
		return ROM{}, fmt.Errorf("rom %q: %w", rom.Name, err)
	}
	status, err := parseStatus(xmlAttr(start.Attr, "status"))
	if err != nil {
		return ROM{}, fmt.Errorf("rom %q: %w", rom.Name, err)
	}
	rom.Status = status
	if rom.Name == "" {
		return ROM{}, fmt.Errorf("rom is missing name")
	}
	return rom, nil
}
