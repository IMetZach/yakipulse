// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

func parseMAME(data []byte, path, member string) (*Datafile, error) {
	dec := newXMLDecoder(data)
	df := &Datafile{
		Path:   path,
		Member: member,
		Header: Header{
			Name:       "MAME",
			Author:     "MAME",
			SystemHint: "mame",
			Format:     FormatMAME,
		},
	}
	seenRoot := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("mame xml: %w", err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch strings.ToLower(start.Name.Local) {
		case "mame":
			seenRoot = true
			if build := xmlAttr(start.Attr, "build"); build != "" {
				df.Header.Version = build
				df.Header.Description = "MAME -listxml " + build
			} else {
				df.Header.Description = "MAME -listxml"
			}
		case "machine":
			game, err := parseMAMEMachine(dec, start)
			if err != nil {
				return nil, err
			}
			df.Games = append(df.Games, game)
		default:
			if err := dec.Skip(); err != nil {
				return nil, fmt.Errorf("mame xml: %w", err)
			}
		}
	}
	if !seenRoot {
		return nil, fmt.Errorf("mame xml: missing <mame> root")
	}
	return df, nil
}

func parseMAMEMachine(dec *xml.Decoder, start xml.StartElement) (Game, error) {
	game := Game{
		Kind:     KindMachine,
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
			return Game{}, fmt.Errorf("mame machine %q: %w", game.Name, err)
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
					return Game{}, fmt.Errorf("mame machine %q: %w", game.Name, err)
				}
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
				game.ROMs = append(game.ROMs, rom)
			case "device_ref":
				if name := xmlAttr(t.Attr, "name"); name != "" {
					game.DeviceRefs = append(game.DeviceRefs, name)
				}
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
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
			default:
				if err := dec.Skip(); err != nil {
					return Game{}, err
				}
			}
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				if game.Name == "" {
					return Game{}, fmt.Errorf("mame machine is missing name")
				}
				return game, nil
			}
		}
	}
}
