package app

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf16"
)

func contentHas(t *testing.T, text string, cased bool, data []byte) bool {
	t.Helper()
	m := newContentMatcher(text, cased)
	ok, err := m.match(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func utf16Bytes(s string, big bool) []byte {
	var b []byte
	if big {
		b = []byte{0xFE, 0xFF}
	} else {
		b = []byte{0xFF, 0xFE}
	}
	for _, u := range utf16.Encode([]rune(s)) {
		if big {
			b = append(b, byte(u>>8), byte(u))
		} else {
			b = append(b, byte(u), byte(u>>8))
		}
	}
	return b
}

func TestContentCase(t *testing.T) {
	data := []byte("first line\nThe Größe of Things\n")
	for _, c := range []struct {
		text  string
		cased bool
		want  bool
	}{
		{"the größe", false, true},
		{"THE GRÖSSE", false, false}, // ß folds to s, not ss
		{"THE GRÖSE", false, true},
		{"the grosse", false, false},
		{"the grose", false, true}, // accents as in the name filter
		{"Größe", true, true},
		{"größe", true, false},
		{"line\nThe", false, true}, // across the line end
		{"missing", false, false},
	} {
		if got := contentHas(t, c.text, c.cased, data); got != c.want {
			t.Errorf("%q cased=%v: %v, want %v", c.text, c.cased, got, c.want)
		}
	}
}

// A text across two blocks is found, also when its runes are longer in
// the file than in the text.
func TestContentBlocks(t *testing.T) {
	for _, pad := range []int{contentBlock - 3, contentBlock - 1, contentBlock, 2*contentBlock - 5} {
		data := append(bytes.Repeat([]byte("x"), pad), "Needle ÄÖÜ"...)
		if !contentHas(t, "needle äöü", false, data) {
			t.Errorf("pad %d: not found without case", pad)
		}
		if !contentHas(t, "Needle ÄÖÜ", true, data) {
			t.Errorf("pad %d: not found with case", pad)
		}
	}
	// The Kelvin sign (3 bytes) folds to k (1 byte).
	data := append(bytes.Repeat([]byte("x"), contentBlock-4), "Kelvin"...)
	if !contentHas(t, "kelvin", false, data) {
		t.Error("Kelvin across blocks not found")
	}
}

func TestContentEncodings(t *testing.T) {
	const text = "Größe"
	for name, data := range map[string][]byte{
		"utf8":     []byte("a Größe b"),
		"utf8 bom": append([]byte{0xEF, 0xBB, 0xBF}, "a Größe b"...),
		"utf16le":  utf16Bytes("a Größe b", false),
		"utf16be":  utf16Bytes("a Größe b", true),
		"1252":     {'a', ' ', 'G', 'r', 0xF6, 0xDF, 'e', ' ', 'b'},
	} {
		if !contentHas(t, text, true, data) {
			t.Errorf("%s: not found with case", name)
		}
		if !contentHas(t, "GRÖSE", false, data) {
			t.Errorf("%s: not found without case", name)
		}
	}
	// UTF-16 across a block.
	data := utf16Bytes(strings.Repeat("y", contentBlock/2-2)+"Größe", false)
	if !contentHas(t, "größe", false, data) {
		t.Error("utf16 across blocks not found")
	}
}

func TestContentBinary(t *testing.T) {
	data := []byte("MZ\x00\x00needle")
	if contentHas(t, "needle", false, data) {
		t.Error("binary file matched")
	}
	late := append(bytes.Repeat([]byte("t"), binaryProbe), "\x00needle"...)
	if !contentHas(t, "needle", false, late) {
		t.Error("NUL after the probe made the file binary")
	}
}

// slowReader gives one block at a time and cancels its context after the
// first.
type slowReader struct {
	r      io.Reader
	cancel func()
}

func (s *slowReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p[:min(len(p), contentBlock)])
	s.cancel()
	return n, err
}

func TestContentCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	data := append(bytes.Repeat([]byte("z"), 4*contentBlock), "needle"...)
	m := newContentMatcher("needle", false)
	ok, err := m.match(ctx, &slowReader{r: bytes.NewReader(data), cancel: cancel})
	if ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v %v, want a cancel", ok, err)
	}
}

func TestContentReadError(t *testing.T) {
	boom := errors.New("boom")
	m := newContentMatcher("needle", false)
	r := io.MultiReader(bytes.NewReader(bytes.Repeat([]byte("a"), 2*contentBlock)), iotestErr{boom})
	if _, err := m.match(context.Background(), r); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
}

type iotestErr struct{ err error }

func (e iotestErr) Read([]byte) (int, error) { return 0, e.err }
