package app

import (
	"bytes"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// TextEncoding is how the bytes of a text file are read.
type TextEncoding int

// The encodings detectText tells apart.
const (
	TextUTF8 TextEncoding = iota
	TextUTF8BOM
	TextUTF16LE
	TextUTF16BE
	TextWindows1252
	TextBinary // not text: a NUL byte near the start
)

// String returns the name of e for the user, the same in every language. A
// binary file shows as hex, without it.
//
//i18n:skip names of encodings
func (e TextEncoding) String() string {
	switch e {
	case TextUTF8BOM:
		return "UTF-8 BOM"
	case TextUTF16LE:
		return "UTF-16 LE"
	case TextUTF16BE:
		return "UTF-16 BE"
	case TextWindows1252:
		return "Windows-1252"
	case TextBinary:
		return "binary"
	}
	return "UTF-8"
}

// detectText tells the encoding of a file from its start: the BOM (UTF-8,
// UTF-16LE, UTF-16BE); without one a NUL byte in the first binaryProbe
// bytes makes it binary, else it is UTF-8 if start is valid, else
// Windows-1252. more tells that the file goes on after start.
func detectText(start []byte, more bool) TextEncoding {
	switch {
	case bytes.HasPrefix(start, []byte{0xEF, 0xBB, 0xBF}):
		return TextUTF8BOM
	case bytes.HasPrefix(start, []byte{0xFF, 0xFE}):
		return TextUTF16LE
	case bytes.HasPrefix(start, []byte{0xFE, 0xFF}):
		return TextUTF16BE
	case bytes.IndexByte(start[:min(len(start), binaryProbe)], 0) >= 0:
		return TextBinary
	case validUTF8Start(start, more):
		return TextUTF8
	}
	return TextWindows1252
}

// decoder returns the decoder of e; nil for UTF-8 without a BOM and for
// binary.
func (e TextEncoding) decoder() *encoding.Decoder {
	switch e {
	case TextUTF16LE:
		return xunicode.UTF16(xunicode.LittleEndian, xunicode.ExpectBOM).NewDecoder()
	case TextUTF16BE:
		return xunicode.UTF16(xunicode.BigEndian, xunicode.ExpectBOM).NewDecoder()
	case TextWindows1252:
		return charmap.Windows1252.NewDecoder()
	}
	return nil
}

// reader returns the text of a file in e as UTF-8: start, already read,
// then the rest r.
func (e TextEncoding) reader(start []byte, r io.Reader) io.Reader {
	if e == TextUTF8BOM {
		return io.MultiReader(bytes.NewReader(start[3:]), r)
	}
	all := io.MultiReader(bytes.NewReader(start), r)
	if d := e.decoder(); d != nil {
		return transform.NewReader(all, d)
	}
	return all
}

// TextPreview is the start of a text file for the viewer.
type TextPreview struct {
	Lines     []string     // with tabs expanded, long lines in pieces
	Encoding  TextEncoding // TextBinary: Lines is empty
	Truncated bool         // the file goes on after limit bytes
}

// Text layout of a preview.
const (
	TextTabWidth = 4    // columns of a tab stop
	TextPiece    = 1024 // runes of a line at most; longer ones are split
)

// ReadText reads at most limit bytes of r as text: the encoding as
// detectText tells (force: never binary, but UTF-8 if valid, else
// Windows-1252), a character cut off at the limit dropped, line ends
// CRLF, LF and CR, tabs expanded to TextTabWidth, lines longer than
// TextPiece runes split.
func ReadText(r io.Reader, limit int, force bool) (TextPreview, error) {
	buf := make([]byte, limit+1)
	n, err := io.ReadFull(r, buf)
	switch err {
	case nil, io.EOF, io.ErrUnexpectedEOF:
	default:
		return TextPreview{}, err
	}
	p := TextPreview{Truncated: n > limit}
	data := buf[:min(n, limit)]
	p.Encoding = detectText(data, p.Truncated)
	if force && p.Encoding == TextBinary {
		p.Encoding = TextWindows1252
		if validUTF8Start(data, p.Truncated) {
			p.Encoding = TextUTF8
		}
	}
	if p.Encoding == TextBinary {
		return p, nil
	}
	if p.Truncated {
		data = cutText(data, p.Encoding)
	}
	var text string
	switch d := p.Encoding.decoder(); {
	case p.Encoding == TextUTF8BOM:
		text = string(data[3:])
	case d != nil:
		b, err := d.Bytes(data)
		if err != nil {
			return TextPreview{}, err
		}
		text = string(b)
	default:
		text = string(data)
	}
	p.Lines = textLines(strings.ToValidUTF8(text, "�"))
	return p, nil
}

// cutText drops a character of e cut off at the end of data.
func cutText(data []byte, e TextEncoding) []byte {
	switch e {
	case TextUTF16LE, TextUTF16BE:
		data = data[:len(data)&^1]
		if len(data) >= 2 {
			hi := data[len(data)-1] // high byte of the last unit
			if e == TextUTF16BE {
				hi = data[len(data)-2]
			}
			if hi >= 0xD8 && hi <= 0xDB { // a high surrogate without its pair
				data = data[:len(data)-2]
			}
		}
	case TextUTF8, TextUTF8BOM:
		for i := len(data) - 1; i >= 0 && i >= len(data)-utf8.UTFMax; i-- {
			if utf8.RuneStart(data[i]) {
				if !utf8.FullRune(data[i:]) {
					data = data[:i]
				}
				break
			}
		}
	}
	return data
}

// textLines splits text into lines (CRLF, LF, CR), expands tabs, shows
// other control characters as "·" and splits
// lines longer than TextPiece runes. A line end at the end makes no empty
// last line.
func textLines(text string) []string {
	var out []string
	var b strings.Builder
	col := 0
	flush := func() {
		out = append(out, b.String())
		b.Reset()
		col = 0
	}
	for i := 0; i < len(text); {
		r, w := utf8.DecodeRuneInString(text[i:])
		i += w
		switch r {
		case '\r':
			if i < len(text) && text[i] == '\n' {
				i++
			}
			flush()
			continue
		case '\n':
			flush()
			continue
		case '\t':
			for n := TextTabWidth - col%TextTabWidth; n > 0; n-- {
				if col == TextPiece {
					flush()
				}
				b.WriteByte(' ')
				col++
			}
			continue
		}
		if unicode.IsControl(r) {
			r = '·'
		}
		if col == TextPiece {
			flush()
		}
		b.WriteRune(r)
		col++
	}
	if b.Len() > 0 {
		flush()
	}
	return out
}
