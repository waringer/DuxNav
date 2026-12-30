package app

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// The criteria of an AdvFilter, by their argument names of the command
// Filter, in canonical order.
const (
	FilterName = iota
	FilterSize
	FilterModified
	FilterCreated
	FilterAttr
	FilterExt
	FilterShow
	numFilterTerms
)

// FilterKeys are the argument names of the criteria, indexed by the
// constants above.
//
//i18n:skip arguments of commands
var FilterKeys = [numFilterTerms]string{"NAME", "SIZE", "MODIFIED", "CREATED", "ATTR", "EXT", "SHOW"}

// What a filter shows besides the criteria (SHOW).
const (
	ShowAllKinds = iota
	ShowFiles    // files only, no folders
	ShowFolders  // folders only, no files
)

// filterNow is the clock of relative times (7d); tests replace it.
var filterNow = func() int64 { return time.Now().Unix() }

// AdvFilter is the advanced filter of a tab: criteria on name, size,
// times, attributes and extension that files must meet; folders always
// pass them, only SHOW hides them. The zero value filters nothing. It is a
// value: Set changes the copy it is called on.
type AdvFilter struct {
	terms   [numFilterTerms]string // the texts as given (trimmed), "" if unset
	name    Pattern
	size    [2]int64 // inclusive, -1 open
	times   [2]timeRange
	attrOn  vfs.Attr
	attrOff vfs.Attr
	ext     []matcher // whole extensions, * and ? as wildcards
	show    int
}

// timeRange is lo <= t < hi; a bound is a time or an age before now.
type timeRange [2]timeBound

type timeBound struct {
	set  bool
	rel  bool  // age: now - v
	unix int64 // the time, or the age in seconds
}

func (b timeBound) at(now int64) int64 {
	if b.rel {
		return now - b.unix
	}
	return b.unix
}

// FilterError is why the text of criterion Key is not valid.
type FilterError struct {
	Key    string
	Reason error
}

func (e FilterError) Error() string { return e.Key + ": " + e.Reason.Error() }
func (e FilterError) Unwrap() error { return e.Reason }

// ParseAdvFilter returns the filter with the criteria of terms (key →
// text, see Set).
func ParseAdvFilter(terms map[string]string) (AdvFilter, error) {
	var f AdvFilter
	for _, k := range FilterKeys {
		if v, ok := terms[k]; ok {
			if err := f.Set(k, v); err != nil {
				return AdvFilter{}, err
			}
		}
	}
	return f, nil
}

// Empty reports whether the filter hides nothing.
func (f AdvFilter) Empty() bool { return f.terms == [numFilterTerms]string{} }

// Get returns the text of criterion key, "" if unset.
func (f AdvFilter) Get(key string) string {
	if i := filterIndex(key); i >= 0 {
		return f.terms[i]
	}
	return ""
}

// Terms returns the criteria set, as key and text, in canonical order.
func (f AdvFilter) Terms() [][2]string {
	var out [][2]string
	for i, v := range f.terms {
		if v != "" {
			out = append(out, [2]string{FilterKeys[i], v})
		}
	}
	return out
}

// Equal reports whether f and g have the same criteria.
func (f AdvFilter) Equal(g AdvFilter) bool { return f.terms == g.terms }

func filterIndex(key string) int {
	for i, k := range FilterKeys {
		if strings.EqualFold(k, key) {
			return i
		}
	}
	return -1
}

// Set sets criterion key (one of FilterKeys) from its text; an empty text
// removes it. On an error f is unchanged.
//   - NAME: a pattern as for Select PATTERN (wildcards, "re:").
//   - SIZE: FROM..TO, either side may be missing, one size, or a comparison
//     (>1MB, >=1MB, <1MB, <=1MB, =1MB); units B, KB, MB, GB, TB (1024),
//     decimals allowed.
//   - MODIFIED, CREATED: FROM..TO of dates (YYYY-MM-DD, the whole day in
//     local time) or ages before now (12h, 7d, 2w, 3m = 90d, 1y = 365d), one
//     date, or a comparison (see parseTimeOp; >7d is older than 7 days).
//   - ATTR: +x or -x for r (read-only), h (hidden), s (system), a (archive).
//   - EXT: extensions separated by commas, with * and ? as wildcards (jp*,
//     htm?, * for any); a leading "." or "*." is dropped.
//   - SHOW: all, files or folders.
func (f *AdvFilter) Set(key, text string) error {
	i := filterIndex(key)
	if i < 0 {

		return fmt.Errorf(`unknown filter "%s"`, key)
	}
	text = strings.TrimSpace(text)
	g := *f
	g.terms[i] = text
	var err error
	switch i {
	case FilterName:
		g.name = Pattern{}
		if text != "" {
			g.name, err = ParseNamePattern(text)
		}
	case FilterSize:
		g.size, err = parseSizeRange(text)
	case FilterModified, FilterCreated:
		g.times[i-FilterModified], err = parseTimeRange(text)
	case FilterAttr:
		g.attrOn, g.attrOff, err = parseAttrs(text)
	case FilterExt:
		g.ext = nil
		var exts []string
		for e := range strings.SplitSeq(text, ",") {
			e = strings.TrimSpace(e)
			if rest, ok := strings.CutPrefix(e, "*."); ok {
				e = rest
			}
			e = strings.TrimPrefix(e, ".")
			if e == "" {
				continue
			}
			if strings.ContainsAny(e, `.\/:"<>|`) {
				return FilterError{FilterKeys[i], i18n.Errorf(`invalid extension "%s"`, e)}
			}
			exts = append(exts, e)
			g.ext = append(g.ext, newMatcher(e, true))
		}
		g.terms[i] = strings.Join(exts, ",")
	case FilterShow:
		switch strings.ToLower(text) {
		case "", "all":
			g.show, g.terms[i] = ShowAllKinds, ""
		case "files":
			g.show, g.terms[i] = ShowFiles, "files" //i18n:skip as typed
		case "folders":
			g.show, g.terms[i] = ShowFolders, "folders" //i18n:skip as typed
		default:
			err = i18n.Errorf(`expected all, files or folders, not "%s"`, text)
		}
	}
	if err != nil {
		return FilterError{FilterKeys[i], err}
	}
	*f = g
	return nil
}

// keep reports whether e passes the filter at time now (unix seconds).
func (f *AdvFilter) keep(e *vfs.Entry, now int64) bool {
	if e.IsDir() {
		return f.show != ShowFiles
	}
	if f.show == ShowFolders {
		return false
	}
	if f.terms[FilterName] != "" && !f.name.Match(e.DisplayName()) {
		return false
	}
	if f.terms[FilterSize] != "" && (f.size[0] >= 0 && e.Size < f.size[0] || f.size[1] >= 0 && e.Size > f.size[1]) {
		return false
	}
	for i, t := range [2]int64{e.ModTime, e.Created} {
		if f.terms[FilterModified+i] != "" && !f.times[i].holds(t, now) {
			return false
		}
	}
	if e.Attr&f.attrOn != f.attrOn || e.Attr&f.attrOff != 0 {
		return false
	}
	if len(f.ext) > 0 {
		name := e.DisplayName()
		dot := strings.LastIndexByte(name, '.')
		if dot <= 0 {
			return false
		}
		ok := false
		for _, x := range f.ext {
			if x.match(name[dot+1:]) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func (r timeRange) holds(t, now int64) bool {
	if t == 0 {
		return false // unknown
	}
	return (!r[0].set || t >= r[0].at(now)) && (!r[1].set || t < r[1].at(now))
}

// splitRange splits FROM..TO; one value without ".." is both sides (one
// is false then).
func splitRange(s string) (from, to string, one bool) {
	if a, b, ok := strings.Cut(s, ".."); ok {
		return strings.TrimSpace(a), strings.TrimSpace(b), false
	}
	return s, s, true
}

var sizeUnits = []struct {
	name string
	mul  float64
}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"B", 1}}

// cutOp splits a comparison operator (>, >=, <, <=, =) off s; op is ""
// without one.
func cutOp(s string) (op, rest string) {
	for _, o := range [...]string{">=", "<=", ">", "<", "="} {
		if r, ok := strings.CutPrefix(s, o); ok {
			return o, strings.TrimSpace(r)
		}
	}
	return "", s
}

func parseSizeRange(s string) ([2]int64, error) {
	r := [2]int64{-1, -1}
	if s == "" {
		return r, nil
	}
	if op, v := cutOp(s); op != "" {
		n, err := parseSize(v)
		if err != nil {
			return r, err
		}
		switch op {
		case ">":
			r[0] = n + 1
		case ">=":
			r[0] = n
		case "<":
			if n == 0 {
				return r, i18n.Errorf("no size is less than 0")
			}
			r[1] = n - 1
		case "<=":
			r[1] = n
		default:
			r = [2]int64{n, n}
		}
		return r, nil
	}
	from, to, _ := splitRange(s)
	if from == "" && to == "" {
		return r, i18n.Errorf("expected a size or a range such as 1MB..10MB")
	}
	for i, v := range [2]string{from, to} {
		if v == "" {
			continue
		}
		n, err := parseSize(v)
		if err != nil {
			return r, err
		}
		r[i] = n
	}
	if r[0] >= 0 && r[1] >= 0 && r[0] > r[1] {
		return r, i18n.Errorf("%s is more than %s", from, to)
	}
	return r, nil
}

func parseSize(s string) (int64, error) {
	num, mul := strings.ToUpper(strings.TrimSpace(s)), 1.0
	for _, u := range sizeUnits {
		if n, ok := strings.CutSuffix(num, u.name); ok {
			num, mul = strings.TrimSpace(n), u.mul
			break
		}
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) || v*mul > math.MaxInt64/2 {
		return 0, i18n.Errorf(`invalid size "%s"`, s)
	}
	return int64(math.Round(v * mul)), nil
}

var ageUnits = map[byte]int64{'h': 3600, 'd': 86400, 'w': 7 * 86400, 'm': 30 * 86400, 'y': 365 * 86400}

func parseTimeRange(s string) (timeRange, error) {
	var r timeRange
	if s == "" {
		return r, nil
	}
	if op, v := cutOp(s); op != "" {
		return parseTimeOp(op, v)
	}
	from, to, one := splitRange(s)
	if from == "" && to == "" {
		return r, i18n.Errorf("expected a date, an age or a range such as 30d..7d")
	}
	for i, v := range [2]string{from, to} {
		if v == "" {
			continue
		}
		b, err := parseTimeBound(v, i == 1)
		if err != nil {
			return r, err
		}
		if one && b.rel {
			return r, i18n.Errorf("an age needs a range or a comparison: <%s or %s.. (newer), >%s or ..%s (older)", v, v, v, v)
		}
		r[i] = b
	}
	if now := filterNow(); r[0].set && r[1].set && r[0].at(now) >= r[1].at(now) {
		return r, i18n.Errorf("%s is not before %s (the older bound comes first, e.g. 30d..7d)", from, to)
	}
	return r, nil
}

// parseTimeOp parses a comparison with a date or an age. For a date, >
// means after the day, >= from the day on, < before the day, <= up to its
// end, = the day. For an age, > means older, < newer; >= and <= include
// the exact age.
func parseTimeOp(op, v string) (timeRange, error) {
	var r timeRange
	if v == "" {
		return r, i18n.Errorf("expected a date or an age after %s", op)
	}
	if op == "=" {
		return parseTimeRange(v) // one date; an age is an error there
	}
	lo, err := parseTimeBound(v, false)
	if err != nil {
		return r, err
	}
	if lo.rel {
		// The bound is the second now - age; r excludes its upper end, and
		// an age one second less moves a bound past that second.
		switch op {
		case ">":
			r[1] = lo
		case ">=":
			lo.unix--
			r[1] = lo
		case "<":
			lo.unix--
			r[0] = lo
		case "<=":
			r[0] = lo
		}
		return r, nil
	}
	hi, _ := parseTimeBound(v, true) // the end of the day
	switch op {
	case ">":
		r[0] = hi
	case ">=":
		r[0] = lo
	case "<":
		r[1] = lo
	case "<=":
		r[1] = hi
	}
	return r, nil
}

// parseTimeBound parses a date or an age; a date as upper bound ends with
// its day.
func parseTimeBound(s string, upper bool) (timeBound, error) {
	if n := len(s); n >= 2 {
		if mul, ok := ageUnits[s[n-1]|0x20]; ok {
			v, err := strconv.ParseFloat(s[:n-1], 64)
			if err == nil && v >= 0 && v < 1e6 {
				return timeBound{set: true, rel: true, unix: int64(v * float64(mul))}, nil
			}
		}
	}
	d, err := time.ParseInLocation("2006-01-02", s, time.Local)
	if err != nil {
		return timeBound{}, i18n.Errorf(`invalid date or age "%s" (YYYY-MM-DD or 12h, 7d, 2w, 3m, 1y)`, s)
	}
	if upper {
		d = d.AddDate(0, 0, 1)
	}
	return timeBound{set: true, unix: d.Unix()}, nil
}

var attrLetters = map[byte]vfs.Attr{'r': vfs.AttrReadOnly, 'h': vfs.AttrHidden, 's': vfs.AttrSystem, 'a': vfs.AttrArchive}

func parseAttrs(s string) (on, off vfs.Attr, err error) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' {
			continue
		}
		if (c != '+' && c != '-') || i+1 >= len(s) {
			return 0, 0, i18n.Errorf(`expected +x or -x with x one of r, h, s, a, not "%s"`, s)
		}
		a, ok := attrLetters[s[i+1]|0x20]
		if !ok {
			return 0, 0, i18n.Errorf(`unknown attribute "%s" (r, h, s, a)`, string([]rune(s[i+1:])[0]))
		}
		if c == '+' {
			on, off = on|a, off&^a
		} else {
			off, on = off|a, on&^a
		}
		i++
	}
	return on, off, nil
}
