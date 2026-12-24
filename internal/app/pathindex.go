package app

import (
	"hash/maphash"
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/waringer/DuxNav/internal/platform/winpath"
)

// pathIndex finds which of many moves concern a path without comparing it
// with each: a job may have moved a hundred thousand files, and the UI
// goroutine asks for every tab, history entry and search hit. The index
// only offers candidates, movedPath decides. The zero value has no moves.
type pathIndex struct {
	moves []Move
	first map[uint64]int32 // hash of From → its first move; nil: few moves
	next  []int32          // for each move the next one with its hash, or -1
	buf   []byte           // reused by candidates
}

// fewMoves is up to how many moves comparing with each is faster than
// looking the folders of a path up.
var fewMoves = 8

var pathSeed = maphash.MakeSeed()

// pathHash hashes a path folded by appendPathFold; tests replace it.
var pathHash = func(folded []byte) uint64 { return maphash.Bytes(pathSeed, folded) }

func newPathIndex(moves []Move) *pathIndex {
	x := &pathIndex{moves: moves}
	if len(moves) <= fewMoves {
		return x
	}
	x.first = make(map[uint64]int32, len(moves))
	x.next = make([]int32, len(moves))
	for i := len(moves) - 1; i >= 0; i-- { // backwards: the first ends up in front
		x.buf = appendPathFold(x.buf[:0], strings.TrimRight(moves[i].From, `\/`))
		h := pathHash(x.buf)
		n, ok := x.first[h]
		if !ok {
			n = -1
		}
		x.first[h], x.next[i] = int32(i), n
	}
	return x
}

// newGoneIndex is newPathIndex for paths that are gone, not moved.
func newGoneIndex(paths []string) *pathIndex {
	moves := make([]Move, len(paths))
	for i, p := range paths {
		moves[i] = Move{p, p}
	}
	return newPathIndex(moves)
}

// candidates yields the moves whose From may be p or a folder above it.
// Those with the same From come in order; a move may come twice.
func (x *pathIndex) candidates(p string) iter.Seq[int] {
	return func(yield func(int) bool) {
		if x.first == nil {
			for i := range x.moves {
				if !yield(i) {
					return
				}
			}
			return
		}
		x.buf = x.buf[:0]
		for start, i := 0, 0; i <= len(p); i++ {
			if i < len(p) && p[i] != '\\' && p[i] != '/' {
				continue
			}
			x.buf = appendPathFold(x.buf, p[start:i]) // now p[:i]
			start = i
			if m, ok := x.first[pathHash(x.buf)]; ok {
				for ; m >= 0; m = x.next[m] {
					if !yield(int(m)) {
						return
					}
				}
			}
		}
	}
}

// from returns the first move, not before move start, that p is in, and
// where p is after it.
func (x *pathIndex) from(p string, start int) (to string, move int, ok bool) {
	for i := range x.candidates(p) {
		if i < start || ok && i >= move {
			continue
		}
		if np, in := movedPath(p, x.moves[i].From, x.moves[i].To); in {
			to, move, ok = np, i, true
		}
	}
	return to, move, ok
}

// inOrder returns where p is after the moves, done one after the other
// (a→b, then b→c moves a to c).
func (x *pathIndex) inOrder(p string) (string, bool) {
	moved := false
	for next := 0; ; {
		np, i, ok := x.from(p, next)
		if !ok {
			return p, moved
		}
		p, next, moved = np, i+1, true
	}
}

// atOnce returns where p is after the moves, done at once (a bulk rename:
// a→b and b→c moves a to b, not to c): the deepest move p is in decides, as
// its To holds the new names of the folders above.
func (x *pathIndex) atOnce(p string) (string, bool) {
	to, depth, move := "", -1, 0
	for i := range x.candidates(p) {
		m := x.moves[i]
		if len(m.From) < depth || len(m.From) == depth && i >= move {
			continue
		}
		if np, ok := movedPath(p, m.From, m.To); ok {
			to, depth, move = np, len(m.From), i
		}
	}
	return to, depth >= 0
}

// has reports whether p is one of the paths or below one.
func (x *pathIndex) has(p string) bool {
	for i := range x.candidates(p) {
		if _, ok := movedPath(p, x.moves[i].From, x.moves[i].To); ok {
			return true
		}
	}
	return false
}

// appendPathFold appends s to b such that paths which samePath calls equal
// become equal.
func appendPathFold(b []byte, s string) []byte { return winpath.AppendKey(b, s) }

// appendFold appends s to b with each letter replaced by the smallest one
// strings.EqualFold calls equal, for names that need not be the same entry.
// (strings.ToLower leaves some apart, e.g. "ſ" and "s".)
func appendFold(b []byte, s string) []byte {
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if 'a' <= c && c <= 'z' {
				c -= 'a' - 'A'
			}
			b = append(b, c)
			i++
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		i += n
		// SimpleFold goes up through the equal letters, then back to the
		// smallest.
		for {
			next := unicode.SimpleFold(r)
			up := next > r
			r = next
			if !up {
				break
			}
		}
		b = utf8.AppendRune(b, r)
	}
	return b
}
