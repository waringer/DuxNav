package app

import (
	"bytes"
	"context"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	xunicode "golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// contentBlock is how much of a file a content search reads at a time.
const contentBlock = 64 << 10

// binaryProbe is the start of a file that tells a binary file (one with a
// NUL byte) from a text file without a UTF-16 BOM.
const binaryProbe = 8 << 10

// contentMatcher finds a text in the content of a file (CONTAINS of a
// search). Without case it ignores case and accents as the name filter
// does (foldRune).
type contentMatcher struct {
	text  string
	cased bool
	pat   []rune // the folded text, without case
	first string // the runes that fold to pat[0], for strings.IndexAny
}

func newContentMatcher(text string, cased bool) contentMatcher {
	m := contentMatcher{text: text, cased: cased}
	if cased || text == "" {
		return m
	}
	for _, r := range text {
		m.pat = append(m.pat, foldRune(r))
	}
	first, _ := utf8.DecodeRuneInString(text)
	m.first = foldsTo(m.pat[0], first)
	return m
}

// foldsTo returns the runes that foldRune maps to r, which orig is one of:
// the accented Latin-1 letters and the cases of r and orig (SimpleFold),
// which is what unicode.ToLower folds together.
func foldsTo(r, orig rune) string {
	var b strings.Builder
	seen := map[rune]bool{}
	add := func(c rune) {
		if !seen[c] && foldRune(c) == r {
			seen[c] = true
			b.WriteRune(c)
		}
	}
	for c := rune(0xC0); c <= 0xFF; c++ {
		add(c)
	}
	for _, s := range []rune{r, orig} {
		for c := s; ; {
			add(c)
			if c = simpleFold(c); c == s {
				break
			}
		}
	}
	return b.String()
}

// simpleFold is unicode.SimpleFold for valid runes and the rune itself
// for others (SimpleFold panics on negative ones).
func simpleFold(r rune) rune {
	if r < 0 || r > utf8.MaxRune {
		return r
	}
	return unicode.SimpleFold(r)
}

// overlap is how many bytes of a block the next one starts with, so that
// a text across two blocks is found: enough for the text in any case.
func (m *contentMatcher) overlap() int {
	if m.cased {
		return len(m.text) - 1
	}
	return len(m.pat)*utf8.UTFMax - 1
}

// match reports whether the content r holds the text. A binary file
// matches nothing. The encoding comes from the BOM (UTF-8, UTF-16LE,
// UTF-16BE); without one the start decides: UTF-8 if it is valid, else
// Windows-1252. ctx is checked between blocks.
func (m *contentMatcher) match(ctx context.Context, r io.Reader) (bool, error) {
	if m.text == "" {
		return true, nil
	}
	start := make([]byte, contentBlock)
	n, err := io.ReadFull(r, start)
	switch err {
	case nil, io.EOF, io.ErrUnexpectedEOF:
	default:
		return false, err
	}
	start = start[:n]
	rest := io.MultiReader(bytes.NewReader(start), r)
	var text io.Reader
	switch {
	case bytes.HasPrefix(start, []byte{0xEF, 0xBB, 0xBF}):
		text = io.MultiReader(bytes.NewReader(start[3:]), r)
	case bytes.HasPrefix(start, []byte{0xFF, 0xFE}):
		text = transform.NewReader(rest, xunicode.UTF16(xunicode.LittleEndian, xunicode.ExpectBOM).NewDecoder())
	case bytes.HasPrefix(start, []byte{0xFE, 0xFF}):
		text = transform.NewReader(rest, xunicode.UTF16(xunicode.BigEndian, xunicode.ExpectBOM).NewDecoder())
	case bytes.IndexByte(start[:min(len(start), binaryProbe)], 0) >= 0:
		return false, nil
	case validUTF8Start(start, n == contentBlock):
		text = rest
	default:
		text = transform.NewReader(rest, charmap.Windows1252.NewDecoder())
	}
	return m.scan(ctx, text)
}

// validUTF8Start reports whether b is valid UTF-8; with more following,
// a rune cut off at the end is fine.
func validUTF8Start(b []byte, more bool) bool {
	if more {
		for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
			if utf8.RuneStart(b[i]) {
				if !utf8.FullRune(b[i:]) {
					b = b[:i]
				}
				break
			}
		}
	}
	return utf8.Valid(b)
}

// scan looks for the text in the UTF-8 stream r, block by block.
func (m *contentMatcher) scan(ctx context.Context, r io.Reader) (bool, error) {
	keep := m.overlap()
	buf := make([]byte, contentBlock+keep)
	have := 0
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		n, err := io.ReadFull(r, buf[have:])
		have += n
		if m.in(buf[:have]) {
			return true, nil
		}
		switch err {
		case nil:
		case io.EOF, io.ErrUnexpectedEOF:
			return false, nil
		default:
			return false, err
		}
		// Keep the end for a text across the blocks, from a rune start.
		from := max(have-keep, 0)
		for from > 0 && !utf8.RuneStart(buf[from]) {
			from--
		}
		have = copy(buf, buf[from:have])
	}
}

// in reports whether b holds the text.
func (m *contentMatcher) in(b []byte) bool {
	if m.cased {
		return bytes.Contains(b, []byte(m.text))
	}
	s := string(b)
	for {
		i := strings.IndexAny(s, m.first)
		if i < 0 {
			return false
		}
		if hasFoldPrefix(s[i:], m.pat) {
			return true
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		s = s[i+n:]
	}
}
