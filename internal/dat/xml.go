// Copyright (c) 2026 Zach
// SPDX-License-Identifier: MIT

package dat

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

func newXMLDecoder(data []byte) *xml.Decoder {
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = charsetReader
	dec.Strict = true
	return dec
}

func charsetReader(charset string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(charset)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return input, nil
	case "iso-8859-1", "latin1", "latin-1", "windows-1252":
		return &latin1Reader{r: input}, nil
	default:
		return nil, fmt.Errorf("unsupported XML charset %q", charset)
	}
}

type latin1Reader struct {
	r    io.Reader
	buf  []byte
	rest []byte
}

func (l *latin1Reader) Read(p []byte) (int, error) {
	if len(l.rest) > 0 {
		n := copy(p, l.rest)
		l.rest = l.rest[n:]
		return n, nil
	}
	if l.buf == nil {
		l.buf = make([]byte, 1024)
	}
	n, err := l.r.Read(l.buf)
	if n == 0 {
		return 0, err
	}
	out := make([]byte, 0, n*2)
	for _, b := range l.buf[:n] {
		if b < 0x80 {
			out = append(out, b)
			continue
		}
		out = append(out, 0xc0|b>>6, 0x80|b&0x3f)
	}
	copied := copy(p, out)
	if copied < len(out) {
		l.rest = append([]byte(nil), out[copied:]...)
	}
	if err == io.EOF && copied > 0 {
		return copied, nil
	}
	return copied, err
}

func xmlAttr(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if strings.EqualFold(a.Name.Local, name) {
			return a.Value
		}
	}
	return ""
}

func skipElement(dec *xml.Decoder, start xml.StartElement) error {
	return dec.Skip()
}

func readChar(dec *xml.Decoder, start xml.StartElement) (string, error) {
	var b strings.Builder
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.CharData:
			b.Write(t)
		case xml.EndElement:
			if t.Name.Local == start.Name.Local {
				return strings.TrimSpace(b.String()), nil
			}
		case xml.StartElement:
			if err := skipElement(dec, t); err != nil {
				return "", err
			}
		}
	}
}
