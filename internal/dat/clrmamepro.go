// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func parseClrMamePro(data []byte, path, member string) (*Datafile, error) {
	p := &cmpParser{lex: newCMPLexer(data)}
	df := &Datafile{
		Path:   path,
		Member: member,
		Header: Header{Format: FormatClrMamePro},
	}
	for {
		tok, err := p.lex.next()
		if err != nil {
			return nil, err
		}
		if tok.kind == cmpEOF {
			break
		}
		if tok.kind != cmpIdent {
			return nil, p.lex.errorf("expected block name, got %s", tok)
		}
		name := strings.ToLower(tok.val)
		if err := p.expect(cmpLParen); err != nil {
			return nil, err
		}
		switch name {
		case "clrmamepro", "emulator":
			if err := parseCMPHeader(p, &df.Header); err != nil {
				return nil, err
			}
		case "game", "machine", "resource":
			game, err := parseCMPGame(p, name)
			if err != nil {
				return nil, err
			}
			df.Games = append(df.Games, game)
		default:
			if err := skipCMPBlock(p); err != nil {
				return nil, err
			}
		}
	}
	if df.Header.Name == "" && len(df.Games) == 0 {
		return nil, fmt.Errorf("clrmamepro: no header or games found")
	}
	return df, nil
}

func parseCMPHeader(p *cmpParser, header *Header) error {
	return parseCMPFields(p, func(key, value string) error {
		switch strings.ToLower(key) {
		case "name":
			header.Name = value
		case "description":
			header.Description = value
		case "version", "date":
			if header.Version == "" || strings.EqualFold(key, "version") {
				header.Version = value
			}
		case "author":
			header.Author = value
		case "homepage", "url":
			if header.Homepage == "" {
				header.Homepage = value
			}
		}
		return nil
	}, nil)
}

func parseCMPGame(p *cmpParser, kindName string) (Game, error) {
	kind := KindGame
	switch kindName {
	case "machine":
		kind = KindMachine
	case "resource":
		kind = KindResource
	}
	game := Game{Kind: kind, Runnable: true}
	err := parseCMPFields(p, func(key, value string) error {
		switch strings.ToLower(key) {
		case "name":
			game.Name = value
		case "description":
			game.Description = value
		case "cloneof":
			game.CloneOf = value
		case "romof":
			game.RomOf = value
		case "sampleof":
			game.SampleOf = value
		case "isbios":
			game.IsBIOS = parseBool(value)
		case "isdevice":
			game.IsDevice = parseBool(value)
		case "runnable":
			game.Runnable = parseBool(value)
		case "year":
			game.Year = value
		case "manufacturer":
			game.Manufacturer = value
		}
		return nil
	}, func(block string) error {
		switch strings.ToLower(block) {
		case "rom", "disk":
			rom, err := parseCMPROM(p, strings.EqualFold(block, "disk"))
			if err != nil {
				return err
			}
			game.ROMs = append(game.ROMs, rom)
			return nil
		case "release":
			rel, err := parseCMPRelease(p)
			if err != nil {
				return err
			}
			game.Releases = append(game.Releases, rel)
			return nil
		case "device_ref":
			name, err := parseCMPNamedBlock(p)
			if err != nil {
				return err
			}
			if name != "" {
				game.DeviceRefs = append(game.DeviceRefs, name)
			}
			return nil
		default:
			return skipCMPBlock(p)
		}
	})
	if err != nil {
		return Game{}, err
	}
	if game.Name == "" {
		return Game{}, fmt.Errorf("clrmamepro %s is missing name", kindName)
	}
	return game, nil
}

func parseCMPROM(p *cmpParser, disk bool) (ROM, error) {
	rom := ROM{Disk: disk, Status: StatusGood}
	var crc, md5, sha1, flags, status string
	err := parseCMPFields(p, func(key, value string) error {
		switch strings.ToLower(key) {
		case "name":
			rom.Name = value
		case "size":
			size, err := parseSize(value)
			if err != nil {
				return err
			}
			rom.Size = size
		case "crc":
			crc = value
		case "md5":
			md5 = value
		case "sha1":
			sha1 = value
		case "flags":
			flags = value
		case "status":
			status = value
		case "merge":
			rom.Merge = value
		}
		return nil
	}, func(block string) error {
		return skipCMPBlock(p)
	})
	if err != nil {
		return ROM{}, err
	}
	if rom.Name == "" {
		return ROM{}, fmt.Errorf("clrmamepro rom is missing name")
	}
	if err := applyROMHashes(&rom, crc, md5, sha1); err != nil {
		return ROM{}, fmt.Errorf("rom %q: %w", rom.Name, err)
	}
	if status != "" {
		st, err := parseStatus(status)
		if err != nil {
			return ROM{}, fmt.Errorf("rom %q: %w", rom.Name, err)
		}
		rom.Status = st
	} else if st := flagsStatus(flags); st != "" {
		rom.Status = st
	}
	return rom, nil
}

func parseCMPRelease(p *cmpParser) (Release, error) {
	var rel Release
	err := parseCMPFields(p, func(key, value string) error {
		switch strings.ToLower(key) {
		case "name":
			rel.Name = value
		case "region":
			rel.Region = value
		case "language":
			rel.Language = value
		case "date":
			rel.Date = value
		case "default":
			rel.Default = parseBool(value)
		}
		return nil
	}, func(block string) error {
		return skipCMPBlock(p)
	})
	return rel, err
}

func parseCMPNamedBlock(p *cmpParser) (string, error) {
	var name string
	err := parseCMPFields(p, func(key, value string) error {
		if strings.EqualFold(key, "name") {
			name = value
		}
		return nil
	}, func(block string) error {
		return skipCMPBlock(p)
	})
	return name, err
}

func parseCMPFields(p *cmpParser, onValue func(key, value string) error, onBlock func(block string) error) error {
	for {
		tok, err := p.lex.next()
		if err != nil {
			return err
		}
		switch tok.kind {
		case cmpRParen:
			return nil
		case cmpEOF:
			return p.lex.errorf("unclosed '('")
		case cmpIdent, cmpString:
			key := tok.val
			next, err := p.lex.next()
			if err != nil {
				return err
			}
			switch next.kind {
			case cmpLParen:
				if onBlock == nil {
					if err := skipCMPBlock(p); err != nil {
						return err
					}
					continue
				}
				if err := onBlock(key); err != nil {
					return err
				}
			case cmpIdent, cmpString:
				if onValue != nil {
					if err := onValue(key, next.val); err != nil {
						return err
					}
				}
			default:
				return p.lex.errorf("expected value or '(' after %q, got %s", key, next)
			}
		default:
			return p.lex.errorf("expected key, got %s", tok)
		}
	}
}

func skipCMPBlock(p *cmpParser) error {
	depth := 1
	for depth > 0 {
		tok, err := p.lex.next()
		if err != nil {
			return err
		}
		switch tok.kind {
		case cmpLParen:
			depth++
		case cmpRParen:
			depth--
		case cmpEOF:
			return p.lex.errorf("unclosed '('")
		}
	}
	return nil
}

type cmpParser struct {
	lex *cmpLexer
}

func (p *cmpParser) expect(kind cmpKind) error {
	tok, err := p.lex.next()
	if err != nil {
		return err
	}
	if tok.kind != kind {
		return p.lex.errorf("expected %s, got %s", kind, tok)
	}
	return nil
}

type cmpKind int

const (
	cmpEOF cmpKind = iota
	cmpIdent
	cmpString
	cmpLParen
	cmpRParen
)

func (k cmpKind) String() string {
	switch k {
	case cmpEOF:
		return "EOF"
	case cmpIdent:
		return "identifier"
	case cmpString:
		return "string"
	case cmpLParen:
		return "'('"
	case cmpRParen:
		return "')'"
	default:
		return "token"
	}
}

type cmpToken struct {
	kind cmpKind
	val  string
}

func (t cmpToken) String() string {
	if t.val != "" {
		return fmt.Sprintf("%s %q", t.kind, t.val)
	}
	return t.kind.String()
}

type cmpLexer struct {
	data []byte
	i    int
	line int
}

func newCMPLexer(data []byte) *cmpLexer {
	return &cmpLexer{data: data, line: 1}
}

func (l *cmpLexer) errorf(format string, args ...any) error {
	return fmt.Errorf("clrmamepro line %d: %s", l.line, fmt.Sprintf(format, args...))
}

func (l *cmpLexer) next() (cmpToken, error) {
	if err := l.skip(); err != nil {
		return cmpToken{}, err
	}
	if l.i >= len(l.data) {
		return cmpToken{kind: cmpEOF}, nil
	}
	switch l.data[l.i] {
	case '(':
		l.i++
		return cmpToken{kind: cmpLParen}, nil
	case ')':
		l.i++
		return cmpToken{kind: cmpRParen}, nil
	case '"':
		s, err := l.quoted()
		if err != nil {
			return cmpToken{}, err
		}
		return cmpToken{kind: cmpString, val: s}, nil
	default:
		return cmpToken{kind: cmpIdent, val: l.ident()}, nil
	}
}

func (l *cmpLexer) skip() error {
	for l.i < len(l.data) {
		c := l.data[l.i]
		if c == '\n' {
			l.line++
			l.i++
			continue
		}
		if unicode.IsSpace(rune(c)) {
			l.i++
			continue
		}
		if c == '/' && l.i+1 < len(l.data) && l.data[l.i+1] == '/' {
			l.i += 2
			for l.i < len(l.data) && l.data[l.i] != '\n' {
				l.i++
			}
			continue
		}
		if c == '/' && l.i+1 < len(l.data) && l.data[l.i+1] == '*' {
			l.i += 2
			closed := false
			for l.i+1 < len(l.data) {
				if l.data[l.i] == '\n' {
					l.line++
				}
				if l.data[l.i] == '*' && l.data[l.i+1] == '/' {
					l.i += 2
					closed = true
					break
				}
				l.i++
			}
			if !closed {
				return l.errorf("unclosed comment")
			}
			continue
		}
		if c == '#' {
			for l.i < len(l.data) && l.data[l.i] != '\n' {
				l.i++
			}
			continue
		}
		return nil
	}
	return nil
}

func (l *cmpLexer) quoted() (string, error) {
	l.i++ // opening quote
	var b strings.Builder
	for l.i < len(l.data) {
		c := l.data[l.i]
		if c == '\n' {
			l.line++
		}
		if c == '"' {
			l.i++
			return b.String(), nil
		}
		if c == '\\' && l.i+1 < len(l.data) {
			l.i++
			switch l.data[l.i] {
			case '"', '\\':
				b.WriteByte(l.data[l.i])
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			default:
				b.WriteByte('\\')
				b.WriteByte(l.data[l.i])
			}
			l.i++
			continue
		}
		b.WriteByte(c)
		l.i++
	}
	return "", l.errorf("unclosed quoted string")
}

func (l *cmpLexer) ident() string {
	start := l.i
	for l.i < len(l.data) {
		c := l.data[l.i]
		if c == '(' || c == ')' || c == '"' || unicode.IsSpace(rune(c)) {
			break
		}
		if c == '/' && l.i+1 < len(l.data) && (l.data[l.i+1] == '/' || l.data[l.i+1] == '*') {
			break
		}
		_, size := utf8.DecodeRune(l.data[l.i:])
		if size < 1 {
			size = 1
		}
		l.i += size
	}
	return string(l.data[start:l.i])
}
