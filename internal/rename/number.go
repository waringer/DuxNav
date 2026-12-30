package rename

import (
	"fmt"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/i18n"
)

// NumberPos is where a Number step puts the number.
type NumberPos uint8

const (
	NumBefore  NumberPos = iota // before the name: number, separator, name
	NumAfter                    // after the name, before the extension
	NumAt                       // after At characters of the name
	NumReplace                  // in place of the name; the extension stays
)

// maxAt is the largest position of NumAt: no name is longer.
const maxAt = 255

// NumberOptions are the settings of a Number step.
type NumberOptions struct {
	Start, Step int64  // the number of the first item and the step to the next
	Width       int    // at least this many digits (leading zeros), 0 for none
	Sep         string // between number and name (NumBefore, NumAfter)
	Pos         NumberPos
	At          int  // NumAt: characters of the name before the number
	FromEnd     bool // NumAt: At counts from the end of the name
}

// Number is a step that numbers the items in the order of the list.
type Number struct{ o NumberOptions }

// NewNumber makes a Number step; values out of range are an error.
func NewNumber(o NumberOptions) (*Number, error) {
	switch {
	case !validStart(o.Start):
		return nil, errStart
	case !validStep(o.Step):
		return nil, errStep
	case o.Width < 0 || o.Width > maxWidth:
		return nil, i18n.Errorf("digits must be a number from 0 to %d", maxWidth)
	case o.At < 0 || o.At > maxAt:
		return nil, i18n.Errorf("position must be a number from 0 to %d", maxAt)
	case o.Pos > NumReplace:
		return nil, fmt.Errorf("unknown position %d", o.Pos)
	}
	return &Number{o: o}, nil
}

// Apply puts the number of c.Index into name.
func (n *Number) Apply(c *Ctx, name string) string {
	num := formatCounter(n.o.Start+int64(c.Index)*n.o.Step, n.o.Width)
	stem, ext := Split(name, c.Item.Dir)
	switch n.o.Pos {
	case NumAfter:
		return stem + n.o.Sep + num + ext
	case NumAt:
		i := runeOffset(stem, n.o.At, n.o.FromEnd)
		return stem[:i] + num + stem[i:] + ext
	case NumReplace:
		return num + ext
	}
	return num + n.o.Sep + stem + ext
}

// runeOffset is the byte offset in s after at characters, counted from the
// start or from the end; beyond either end it is the end (or the start).
func runeOffset(s string, at int, fromEnd bool) int {
	n := utf8.RuneCountInString(s)
	at = min(at, n)
	if fromEnd {
		at = n - at
	}
	return byteOffset(s, at)
}
