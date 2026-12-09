package dnd

import (
	"encoding/binary"
	"testing"
)

// buildCIDA lays out a CIDA: header, offset array, then the ID lists, each a
// chain of items (size, payload) ending in a 0 terminator.
func buildCIDA(lists ...[][]byte) []byte {
	n := len(lists) - 1 // lists[0] is the parent folder
	hdr := 4 + (n+1)*4
	b := make([]byte, hdr)
	binary.LittleEndian.PutUint32(b, uint32(n))
	for i, items := range lists {
		binary.LittleEndian.PutUint32(b[4+4*i:], uint32(len(b)))
		for _, it := range items {
			b = binary.LittleEndian.AppendUint16(b, uint16(2+len(it)))
			b = append(b, it...)
		}
		b = append(b, 0, 0)
	}
	return b
}

func TestValidCIDA(t *testing.T) {
	good := buildCIDA([][]byte{{1, 2}}, [][]byte{{3}}, [][]byte{{4, 5, 6}})
	set := func(b []byte, at int, v uint32) []byte {
		c := append([]byte(nil), b...)
		binary.LittleEndian.PutUint32(c[at:], v)
		return c
	}
	tests := []struct {
		name string
		b    []byte
		want bool
	}{
		{"valid", good, true},
		{"empty parent", buildCIDA(nil, [][]byte{{1}}), true},
		{"nil", nil, false},
		{"short header", good[:3], false},
		{"zero count", set(good, 0, 0), false},
		{"huge count", set(good, 0, 1<<31), false},
		{"count beyond block", set(good, 0, 1000), false},
		{"offset array truncated", good[:10], false},
		{"offset past end", set(good, 8, uint32(len(good))), false},
		{"offset far outside", set(good, 8, 1<<31), false},
		{"offset wraps", set(good, 8, 0xFFFFFFFF), false},
		{"offset into offset array", set(good, 8, 4), false},
		{"terminator missing", good[:len(good)-2], false},
		{"terminator half", good[:len(good)-1], false},
		{"item size 1", set(good, 4, uint32(len(good)-3)), false},
		{"item runs past end", func() []byte {
			c := append([]byte(nil), good...)
			binary.LittleEndian.PutUint16(c[len(c)-6:], 0xFFFF)
			return c
		}(), false},
	}
	for _, tt := range tests {
		if got := validCIDA(tt.b); got != tt.want {
			t.Errorf("%s: validCIDA = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestCIDAOffsets(t *testing.T) {
	b := buildCIDA([][]byte{{1}}, [][]byte{{2}}, [][]byte{{3}})
	if !validCIDA(b) {
		t.Fatal("built block invalid")
	}
	offs := cidaOffsets(b)
	if len(offs) != 3 {
		t.Fatalf("got %d offsets, want 3", len(offs))
	}
	for i, off := range offs {
		if off != binary.LittleEndian.Uint32(b[4+4*i:]) || int(off) >= len(b) {
			t.Errorf("offset %d = %d", i, off)
		}
	}
}
