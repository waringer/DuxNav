package rename

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		dir       bool
		stem, ext string
	}{
		{"a.txt", false, "a", ".txt"},
		{"a.tar.gz", false, "a.tar", ".gz"},
		{".gitignore", false, ".gitignore", ""},
		{".config.json", false, ".config", ".json"},
		{"README", false, "README", ""},
		{"photos.2024", true, "photos.2024", ""},
	} {
		stem, ext := Split(tc.name, tc.dir)
		if stem != tc.stem || ext != tc.ext {
			t.Errorf("Split(%q, %v) = %q, %q; want %q, %q", tc.name, tc.dir, stem, ext, tc.stem, tc.ext)
		}
	}
}

var when = time.Date(2026, 11, 24, 15, 4, 5, 0, time.UTC)

func file(name string) Item {
	return Item{Name: name, Size: 1234, ModTime: when, Parent: "Holiday"}
}

func folder(name string) Item {
	return Item{Name: name, Dir: true, Size: 99, ModTime: when, Parent: "Holiday"}
}

func TestPattern(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		item    Item
		index   int
		want    string
	}{
		{"{name}{ext}", file("a.tar.gz"), 0, "a.tar.gz"},
		{"{name}{ext}", file(".gitignore"), 0, ".gitignore"},
		{"{name}_x{ext}", file("README"), 0, "README_x"},
		{"{name}_x{ext}", folder("v1.2"), 0, "v1.2_x"},
		{"{NAME}{Ext}", file("a.txt"), 0, "a.txt"},
		{"{counter}", file("a"), 0, "1"},
		{"{counter:3}", file("a"), 0, "001"},
		{"{counter:3}", file("a"), 41, "042"},
		{"{counter:3}", file("a"), 999, "1000"},
		{"{counter::0}", file("a"), 0, "0"},
		{"{counter::0}", file("a"), 2, "2"},
		{"{counter:3:10:5}", file("a"), 0, "010"},
		{"{counter:3:10:5}", file("a"), 2, "020"},
		{"{counter:2::10}", file("a"), 1, "11"},
		{"{counter:::3}", file("a"), 2, "7"},
		{"{counter:3:}", file("a"), 4, "005"},
		{"{counter::1000000000:1000000000}", file("a"), 2, "3000000000"},
		{"{counter:2:10:-1}", file("a"), 3, "07"},
		{"{counter:3:1:-1}", file("a"), 3, "-002"},
		{"{counter::-1}", file("a"), 0, "-1"},
		{"{counter:::-1000000000}", file("a"), 1, "-999999999"},
		{"{date}", file("a"), 0, "2026-11-24"},
		{"{date:20060102_1504}", file("a"), 0, "20261124_1504"},
		{"{date:15:04}", file("a"), 0, "15:04"},
		{"{parent} {size}{ext}", file("a.jpg"), 0, "Holiday 1234.jpg"},
		{"{parent} {size}", folder("a"), 0, "Holiday "},
		{"{{name}} }{name}", file("a.txt"), 0, "{name}} }a"},
		{"plain", file("a.txt"), 0, "plain"},
		{"", file("a.txt"), 0, ""},
	} {
		p, err := NewPattern(tc.pattern)
		if err != nil {
			t.Errorf("NewPattern(%q): %v", tc.pattern, err)
			continue
		}
		c := Ctx{Item: tc.item, Index: tc.index, Count: 1000}
		if got := p.Apply(&c, tc.item.Name); got != tc.want {
			t.Errorf("%q on %q (index %d) = %q, want %q", tc.pattern, tc.item.Name, tc.index, got, tc.want)
		}
		if p.String() != tc.pattern {
			t.Errorf("String() = %q, want %q", p.String(), tc.pattern)
		}
	}
}

// TestHints: every suggested placeholder parses (an open one with an
// argument added), and every placeholder is suggested.
func TestHints(t *testing.T) {
	seen := map[string]bool{}
	for _, h := range Hints {
		src := h.Text
		if strings.HasSuffix(src, ":") {
			src += "3}"
		}
		if _, err := NewPattern(src); err != nil {
			t.Errorf("hint %q: %v", h.Text, err)
		}
		if !strings.HasPrefix(string(h.Label), strings.TrimSuffix(h.Text, ":")) {
			t.Errorf("label %q does not start with %q", h.Label, h.Text)
		}
		name, _, _ := strings.Cut(strings.Trim(h.Text, "{}:"), ":")
		seen[name] = true
	}
	for _, name := range []string{"name", "ext", "counter", "date", "parent", "size"} {
		if !seen[name] {
			t.Errorf("{%s} not suggested", name)
		}
	}
}

func TestPatternErrors(t *testing.T) {
	for _, tc := range []struct {
		pattern string
		col     int
		msg     string
	}{
		{"{nme}", 1, "unknown placeholder {nme}"},
		{"ab{name", 3, "unterminated"},
		{"äb{x}", 3, "unknown placeholder {x}"},
		{"{counter:x}", 1, "digits must be a number"},
		{"{counter:0}", 1, "digits must be a number"},
		{"{counter:21}", 1, "digits must be a number"},
		{"{counter::x}", 1, "start must be a number from -1000000000 to 1000000000"},
		{"{counter::-1000000001}", 1, "start must be a number"},
		{"{counter::1000000001}", 1, "start must be a number"},
		{"{counter:::0}", 1, "step must be a number from -1000000000 to 1000000000 other than 0"},
		{"{counter:::-1000000001}", 1, "step must be a number"},
		{"{counter:::x}", 1, "step must be a number"},
		{"a{counter:1:2:3:4}", 2, "at most digits:start:step"},
		{"{date:}", 1, "layout is empty"},
		{"{name}{ext:x}", 7, "{ext} takes no argument"},
		{"{}", 1, "unknown placeholder {}"},
	} {
		_, err := NewPattern(tc.pattern)
		var se *SyntaxError
		if !errors.As(err, &se) {
			t.Errorf("NewPattern(%q) = %v, want a SyntaxError", tc.pattern, err)
			continue
		}
		if se.Col != tc.col || !strings.Contains(se.Err.Error(), tc.msg) {
			t.Errorf("NewPattern(%q) = column %d %q, want column %d containing %q", tc.pattern, se.Col, se.Err, tc.col, tc.msg)
		}
	}
}

// TestPipeline checks that a step sees the name the previous step made.
func TestPipeline(t *testing.T) {
	p1, _ := NewPattern("{name}{ext}.bak")
	p2, _ := NewPattern("{counter:2}_{name}{ext}")
	rows := Pipeline{p1, p2}.Preview([]Item{file("a.txt"), file("b.txt")}, nil)
	for i, want := range []string{"01_a.txt.bak", "02_b.txt.bak"} {
		if rows[i].New != want || rows[i].Issue != None {
			t.Errorf("row %d = %q %v, want %q ok", i, rows[i].New, rows[i].Issue, want)
		}
	}
	rows = Pipeline(nil).Preview([]Item{file("a.txt")}, []string{"a.txt"})
	if rows[0].New != "a.txt" || rows[0].Issue != Unchanged {
		t.Errorf("empty pipeline: %q %v, want a.txt unchanged", rows[0].New, rows[0].Issue)
	}
}

// TestPreviewTree: each folder counts on its own ({counter} and Number) and
// is checked against its own names; the rows keep the order of the items.
func TestPreviewTree(t *testing.T) {
	in := func(folder, name string) Item {
		it := file(name)
		it.Folder = folder
		return it
	}
	items := []Item{in("", "x.txt"), in("sub", "a.txt"), in("", "y.txt"), in("sub", "b.txt"), in("sub2", "c.txt")}
	pat, _ := NewPattern("p{counter:2}{ext}")
	num, _ := NewNumber(NumberOptions{Start: 1, Step: 1, Sep: "_"})
	existing := map[string][]string{
		"":     {"x.txt", "y.txt"},
		"sub":  {"a.txt", "b.txt"},
		"sub2": {"c.txt", "1_p01.txt"}, // taken in sub2 only
	}
	rows := Pipeline{pat, num}.PreviewTree(items, existing)
	want := []struct{ folder, old, new string }{
		{"", "x.txt", "1_p01.txt"},
		{"sub", "a.txt", "1_p01.txt"},
		{"", "y.txt", "2_p02.txt"},
		{"sub", "b.txt", "2_p02.txt"},
		{"sub2", "c.txt", "1_p01.txt"},
	}
	for i, w := range want {
		r := rows[i]
		if r.Folder != w.folder || r.Old != w.old || r.New != w.new {
			t.Errorf("row %d = %s/%s → %s, want %s/%s → %s", i, r.Folder, r.Old, r.New, w.folder, w.old, w.new)
		}
	}
	for i, r := range rows {
		if wantIssue := map[bool]Issue{true: Exists, false: None}[i == 4]; r.Issue != wantIssue {
			t.Errorf("row %d (%s/%s): issue %v, want %v", i, r.Folder, r.Old, r.Issue, wantIssue)
		}
	}

	// A swap inside a subfolder is no conflict.
	swap, _ := NewPattern("{name}{ext}")
	rows = Pipeline{swap, swapStep{"a.txt": "b.txt", "b.txt": "a.txt"}}.PreviewTree(items[1:4:4], existing)
	if rows[0].New != "b.txt" || rows[0].Issue != None || rows[2].New != "a.txt" || rows[2].Issue != None {
		t.Errorf("swap in sub: %+v", rows)
	}
}

// TestPreviewFolders: the count runs over all folders, the check is per
// folder: the same name in two folders is no conflict, in one it is.
func TestPreviewFolders(t *testing.T) {
	in := func(folder, name string) Item {
		it := file(name)
		it.Folder = folder
		return it
	}
	items := []Item{in("", "x.txt"), in("sub", "a.txt"), in("", "y.txt"), in("sub", "b.txt")}
	pat, _ := NewPattern("p{counter:2}{ext}")
	num, _ := NewNumber(NumberOptions{Start: 1, Step: 1, Sep: "_"})
	existing := map[string][]string{
		"":    {"x.txt", "y.txt", "2_p02.txt"}, // taken in "" only
		"sub": {"a.txt", "b.txt", "4_p04.txt"},
	}
	rows := Pipeline{pat, num}.PreviewFolders(items, existing)
	for i, want := range []Row{
		{Old: "x.txt", New: "1_p01.txt"},
		{Old: "a.txt", New: "2_p02.txt", Folder: "sub"},
		{Old: "y.txt", New: "3_p03.txt"},
		{Old: "b.txt", New: "4_p04.txt", Folder: "sub", Issue: Exists},
	} {
		r := rows[i]
		r.Detail = nil
		if r != want {
			t.Errorf("row %d = %+v, want %+v", i, r, want)
		}
	}

	same, _ := NewPattern("s")
	rows = Pipeline{same}.PreviewFolders(items[:2], existing)
	if n := Blocking(rows); n != 0 {
		t.Errorf("the same name in two folders: %+v", rows)
	}
	rows = Pipeline{same}.PreviewFolders(items[1:4], existing)
	if rows[0].Issue != Duplicate || rows[1].Issue != None || rows[2].Issue != Duplicate {
		t.Errorf("the same name in one folder: %+v", rows)
	}
}

// swapStep renames by a fixed map, other names stay.
type swapStep map[string]string

func (s swapStep) Apply(_ *Ctx, name string) string {
	if n, ok := s[name]; ok {
		return n
	}
	return name
}

func setCaseless(t *testing.T, on bool) {
	old := key
	key = func(name string) string { return name }
	if on {
		key = strings.ToUpper
	}
	t.Cleanup(func() { key = old })
}

type rn struct{ old, new string }

func check(pairs []rn, existing ...string) []Row {
	rows := make([]Row, len(pairs))
	for i, p := range pairs {
		rows[i] = Row{Old: p.old, New: p.new}
	}
	Check(rows, existing)
	return rows
}

func issues(rows []Row) string {
	s := make([]string, len(rows))
	for i, r := range rows {
		s[i] = r.Issue.String()
	}
	return strings.Join(s, ",")
}

func TestCheck(t *testing.T) {
	setCaseless(t, true)
	folder := []string{"a", "b", "c", "x", "keep"}
	for _, tc := range []struct {
		name  string
		pairs []rn
		want  string
	}{
		{"plain", []rn{{"a", "n1"}, {"b", "n2"}}, "ok,ok"},
		{"unchanged", []rn{{"a", "a"}, {"b", "n"}}, "unchanged,ok"},
		{"swap", []rn{{"a", "b"}, {"b", "a"}}, "ok,ok"},
		{"ring", []rn{{"a", "b"}, {"b", "c"}, {"c", "a"}}, "ok,ok,ok"},
		{"chain", []rn{{"a", "b"}, {"b", "c"}, {"c", "n"}}, "ok,ok,ok"},
		{"case only", []rn{{"a", "A"}}, "ok"},
		{"target keeps its name", []rn{{"a", "b"}, {"b", "b"}}, "exists,unchanged"},
		{"target outside the set", []rn{{"a", "x"}}, "exists"},
		{"target outside, other case", []rn{{"a", "X"}}, "exists"},
		{"duplicate", []rn{{"a", "n"}, {"b", "n"}, {"c", "m"}}, "duplicate,duplicate,ok"},
		{"duplicate by case", []rn{{"a", "n"}, {"b", "N"}}, "duplicate,duplicate"},
		{"empty", []rn{{"a", ""}}, "invalid"},
		{"slash", []rn{{"a", "n/m"}}, "invalid"},
		{"too long", []rn{{"a", strings.Repeat("n", 256)}}, "too long"},
		{"just long enough", []rn{{"a", strings.Repeat("n", 255)}}, "ok"},
	} {
		if got := issues(check(tc.pairs, folder...)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestCheckCaseSensitive is Check where case matters (Linux).
func TestCheckCaseSensitive(t *testing.T) {
	setCaseless(t, false)
	folder := []string{"a", "b", "x"}
	for _, tc := range []struct {
		name  string
		pairs []rn
		want  string
	}{
		{"other case is free", []rn{{"a", "X"}}, "ok"},
		{"no duplicate by case", []rn{{"a", "n"}, {"b", "N"}}, "ok,ok"},
		{"exact duplicate", []rn{{"a", "n"}, {"b", "n"}}, "duplicate,duplicate"},
		{"exists", []rn{{"a", "x"}}, "exists"},
	} {
		if got := issues(check(tc.pairs, folder...)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestCheckWindowsNames(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows name rules")
	}
	rows := check([]rn{{"a", "con.txt"}, {"b", "a:b"}, {"c", "end."}, {"d", "end "}})
	if got := issues(rows); got != "invalid,invalid,ok,ok" {
		t.Fatalf("issues = %s", got)
	}
	if !strings.Contains(rows[1].Detail.Error(), `':'`) {
		t.Errorf("detail %q does not name the character", rows[1].Detail)
	}
	// 255 UTF-16 units: a character outside the BMP counts twice
	rows = check([]rn{{"a", strings.Repeat("😀", 128)}, {"b", strings.Repeat("😀", 127) + "n"}})
	if got := issues(rows); got != "too long,ok" {
		t.Errorf("UTF-16 length: %s, want too long,ok", got)
	}
}

func TestCheckDetail(t *testing.T) {
	setCaseless(t, true)
	rows := check([]rn{{"a", "n"}, {"b", "n"}, {"c", "x"}, {"d", "keep"}, {"keep", "keep"}}, "x", "keep")
	for i, want := range []string{`"b" gets the same name`, `"a" gets the same name`, `"x" already exists`, `"keep" already exists and keeps its name`, "<nil>"} {
		if got := fmt.Sprint(rows[i].Detail); got != want {
			t.Errorf("row %d detail = %q, want %q", i, got, want)
		}
	}
	if n := Blocking(rows); n != 4 {
		t.Errorf("Blocking = %d, want 4", n)
	}
}

// TestCheckResets checks that a second Check forgets the issues of the first.
func TestCheckResets(t *testing.T) {
	rows := check([]rn{{"a", "n"}, {"b", "n"}})
	rows[1].New = "m"
	Check(rows, nil)
	if got := issues(rows); got != "ok,ok" {
		t.Errorf("after fixing: %s, want ok,ok", got)
	}
}

func benchItems(n int) ([]Item, []string) {
	items := make([]Item, n)
	names := make([]string, n)
	for i := range items {
		names[i] = fmt.Sprintf("IMG_%06d.jpg", i)
		items[i] = Item{Name: names[i], Size: int64(i), ModTime: when, Parent: "Holiday"}
	}
	return items, names
}

func BenchmarkPreview(b *testing.B) {
	p, err := NewPattern("{parent}_{counter:5}{ext}")
	if err != nil {
		b.Fatal(err)
	}
	for _, n := range []int{1000, 100000} {
		items, names := benchItems(n)
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			for b.Loop() {
				rows := Pipeline{p}.Preview(items, names)
				if Blocking(rows) != 0 {
					b.Fatal("unexpected conflict")
				}
			}
		})
	}
}
