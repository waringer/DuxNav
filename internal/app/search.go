package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/job"
	"github.com/waringer/DuxNav/internal/platform"
	"github.com/waringer/DuxNav/internal/vfs"
)

// SearchRoot is the route of search results: a search is the virtual
// location SearchRoot + `\` + its parts (FormatSearchPath).
const SearchRoot = "::search" //i18n:skip a location

// SearchQuery is a recursive search: the folder it starts in, the criteria
// of the hits (as for the command Filter), a text the files must contain
// and whether hidden and system entries count (they are neither hits nor
// searched in when not).
type SearchQuery struct {
	From   string
	Filter AdvFilter
	// Contains is a text the content of a hit holds ("" for any); with
	// it, folders are no hits. Case tells upper and lower case apart.
	Contains string
	Case     bool
	Vis      Visibility
}

// IsSearch reports whether p is the location of a search.
func IsSearch(p string) bool {
	return len(p) > len(SearchRoot) && strings.EqualFold(p[:len(SearchRoot)], SearchRoot) && p[len(SearchRoot)] == '\\'
}

// FormatSearchPath returns the location of q. Equal searches have equal
// locations: the parts come in a fixed order (FROM, the criteria in the
// order of FilterKeys, CONTAINS, CASE, HIDDEN, SYSTEM). CASE is there only
// when it is yes. HIDDEN and SYSTEM are always there and come last, so the
// location never ends with a quote (normalize trims quotes).
//
//i18n:skip a location, read by ParseSearchPath
func FormatSearchPath(q SearchQuery) string {
	var b strings.Builder
	b.WriteString(SearchRoot)
	b.WriteByte('\\')
	b.WriteString("FROM=")
	b.WriteString(quoteSearchValue(q.From))
	for _, kv := range q.Filter.Terms() {
		b.WriteByte(' ')
		b.WriteString(kv[0])
		b.WriteByte('=')
		b.WriteString(quoteSearchValue(kv[1]))
	}
	if q.Contains != "" {
		b.WriteString(" CONTAINS=")
		b.WriteString(quoteSearchValue(q.Contains))
		if q.Case {
			b.WriteString(" CASE=yes")
		}
	}
	fmt.Fprintf(&b, " HIDDEN=%s SYSTEM=%s", yesNo(q.Vis.Hidden), yesNo(q.Vis.System))
	return b.String()
}

//i18n:skip values in a location
func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// quoteSearchValue quotes v if it is empty or holds a blank or a quote;
// a quote inside is doubled.
func quoteSearchValue(v string) string {
	if v != "" && !strings.ContainsAny(v, " \t\"") {
		return v
	}
	return `"` + strings.ReplaceAll(v, `"`, `""`) + `"`
}

// ParseSearchPath returns the search of the location p (see
// FormatSearchPath; keys are matched ignoring case). FROM is required and
// must be an absolute path.
func ParseSearchPath(p string) (SearchQuery, error) {
	if !IsSearch(p) {
		return SearchQuery{}, fmt.Errorf(`not a search: "%s"`, p)
	}
	q, err := parseSearch(p)
	if err != nil {
		return SearchQuery{}, fmt.Errorf("search: %w", err)
	}
	return q, nil
}

// parseSearch is ParseSearchPath for a p that is a search (IsSearch); its
// errors do not say that they are about one.
func parseSearch(p string) (SearchQuery, error) {
	var q SearchQuery
	rest := p[len(SearchRoot)+1:]
	terms := map[string]string{}
	seen := map[string]bool{}
	for {
		rest = strings.TrimLeft(rest, " \t")
		if rest == "" {
			break
		}
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 || strings.ContainsAny(rest[:eq], " \t\"") {
			return SearchQuery{}, fmt.Errorf(`expected KEY=value at "%s"`, rest)
		}
		key := strings.ToUpper(rest[:eq])
		rest = rest[eq+1:]
		var val string
		if strings.HasPrefix(rest, `"`) {
			var b strings.Builder
			i, closed := 1, false
			for i < len(rest) {
				if rest[i] == '"' {
					if i+1 < len(rest) && rest[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					closed = true
					i++
					break
				}
				b.WriteByte(rest[i])
				i++
			}
			if !closed {
				return SearchQuery{}, fmt.Errorf("%s: missing closing quote", key)
			}
			if i < len(rest) && rest[i] != ' ' && rest[i] != '\t' {
				return SearchQuery{}, fmt.Errorf("%s: blank expected after the quote", key)
			}
			val, rest = b.String(), rest[i:]
		} else {
			end := strings.IndexAny(rest, " \t")
			if end < 0 {
				end = len(rest)
			}
			val, rest = rest[:end], rest[end:]
			if strings.Contains(val, `"`) {
				return SearchQuery{}, fmt.Errorf("%s: stray quote", key)
			}
		}
		if seen[key] {
			return SearchQuery{}, fmt.Errorf("%s given twice", key)
		}
		seen[key] = true
		switch key {
		case "FROM":
			q.From = val
		case "CONTAINS":
			if val == "" {
				return SearchQuery{}, errors.New("CONTAINS needs a text")
			}
			q.Contains = val
		case "HIDDEN", "SYSTEM", "CASE":
			var on bool
			switch strings.ToLower(val) {
			case "yes":
				on = true
			case "no":
			default:
				return SearchQuery{}, fmt.Errorf(`%s: expected yes or no, not "%s"`, key, val)
			}
			switch key {
			case "HIDDEN":
				q.Vis.Hidden = on
			case "SYSTEM":
				q.Vis.System = on
			default:
				q.Case = on
			}
		default:
			if filterIndex(key) < 0 {
				return SearchQuery{}, fmt.Errorf(`unknown part "%s"`, key)
			}
			terms[key] = val
		}
	}
	if q.From == "" {
		return SearchQuery{}, errors.New("FROM is missing")
	}
	if seen["CASE"] && q.Contains == "" {
		return SearchQuery{}, errors.New("CASE needs CONTAINS")
	}
	if IsPseudo(q.From) || !filepath.IsAbs(q.From) && !isUNC(q.From) {
		return SearchQuery{}, fmt.Errorf(`FROM must be a folder, not "%s"`, q.From)
	}
	q.From = normalize(q.From)
	f, err := ParseAdvFilter(terms)
	if err != nil {
		return SearchQuery{}, err
	}
	q.Filter = f
	return q, nil
}

func isUNC(p string) bool {
	_, _, ok := vfs.SplitUNC(p)
	return ok
}

// badSearch names a location that is no valid search.
const badSearch i18n.Msg = "location\x04Search"

// what names what q looks for: its name pattern and the text, else its
// criteria.
func (q SearchQuery) what() string {
	n := q.Filter.Get("NAME")
	switch {
	case q.Contains != "" && n != "":
		return i18n.Tf(`%s containing "%s"`, n, q.Contains)
	case q.Contains != "":
		return i18n.Tf(`containing "%s"`, q.Contains)
	case n != "":
		return n
	}
	var parts []string
	for _, kv := range q.Filter.Terms() {
		parts = append(parts, kv[0]+"="+kv[1])
	}
	if len(parts) == 0 {
		return "*"
	}
	return strings.Join(parts, " ")
}

// SearchLabel names the search p in tabs and the path bar: what it looks
// for.
func SearchLabel(p string) string {
	q, err := ParseSearchPath(p)
	if err != nil {
		return i18n.T(badSearch)
	}
	return i18n.Tf("Search: %s", q.what())
}

// SearchTitle is the window title of the search p: what it looks for and
// where.
func SearchTitle(p string) string {
	q, err := ParseSearchPath(p)
	if err != nil {
		return i18n.T(badSearch)
	}
	return i18n.Tf("Search %s in %s", q.what(), q.From)
}

// hit reports whether e is a hit of a search with the criteria of f at
// time now. Files must meet all criteria (as with keep). A folder is a hit
// unless SHOW=files, SIZE or EXT is set (they are about files), and if its
// name, times and attributes meet the criteria.
func (f *AdvFilter) hit(e *vfs.Entry, now int64) bool {
	if !e.IsDir() {
		return f.keep(e, now)
	}
	if f.show == ShowFiles || f.terms[FilterSize] != "" || len(f.ext) > 0 {
		return false
	}
	if f.terms[FilterName] != "" && !f.name.Match(e.DisplayName()) {
		return false
	}
	for i, t := range [2]int64{e.ModTime, e.Created} {
		if f.terms[FilterModified+i] != "" && !f.times[i].holds(t, now) {
			return false
		}
	}
	return e.Attr&f.attrOn == f.attrOn && e.Attr&f.attrOff == 0
}

// SearchReport collects what a search skipped: folders it could not read
// and files whose content it could not read (CONTAINS). It is safe for
// concurrent use.
type SearchReport struct {
	mu      sync.Mutex
	skipped int
	files   int     // of skipped
	list    []error // the first maxSkippedListed (describeLinkError)
}

// maxSkippedListed limits the folders and files a SearchReport names.
const maxSkippedListed = 50

func (r *SearchReport) skip(path string, file bool, err error) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.skipped++
	if file {
		r.files++
	}
	if len(r.list) < maxSkippedListed {
		r.list = append(r.list, describeLinkError(path, "", err))
	}
	r.mu.Unlock()
}

// Skipped returns how many folders and files were skipped and the first
// of them with the reason (at most 50).
func (r *SearchReport) Skipped() (int, []error) {
	if r == nil {
		return 0, nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.skipped, append([]error(nil), r.list...)
}

// SkippedFiles returns how many of the skipped were files.
func (r *SearchReport) SkippedFiles() int {
	if r == nil {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.files
}

type searchReportKey struct{}

// WithSearchReport returns ctx carrying r: SearchFS.List records in it the
// folders it skips.
func WithSearchReport(ctx context.Context, r *SearchReport) context.Context {
	return context.WithValue(ctx, searchReportKey{}, r)
}

// SearchFS lists searches (locations made by FormatSearchPath): it
// searches the folder tree below FROM with Base and lists the hits.
// Entries are named by their full path; Ext.Display is the name and
// Ext.Origin the folder relative to FROM ("" for FROM itself).
type SearchFS struct {
	Base vfs.Provider
	// Slots is the number of folders read at the same time; 0 picks it by
	// the kind of volume of FROM (job.DefaultSlots).
	Slots int
	// MaxContent returns the largest file in bytes whose content CONTAINS
	// reads; nil or a value <= 0 is DefaultSearchMaxFileSize MB. It is
	// called on the goroutines of the search.
	MaxContent func() int64
}

// DefaultSearchMaxFileSize is the largest file in MB whose content a
// search reads when the settings give none.
const DefaultSearchMaxFileSize = 64

// maxContent is the largest file whose content s reads, in bytes.
func (s SearchFS) maxContent() int64 {
	if s.MaxContent != nil {
		if n := s.MaxContent(); n > 0 {
			return n
		}
	}
	return DefaultSearchMaxFileSize << 20
}

var _ vfs.Provider = SearchFS{}

// How often hits are passed on while searching: after searchBatch hits or
// searchFlush, whichever comes first.
const searchBatch = 256

var searchFlush = 100 * time.Millisecond

// List runs the search dir. Links to folders (symbolic links, junctions)
// are hits but not searched in; folders that cannot be read are skipped
// and recorded in the SearchReport of ctx. If FROM cannot be read, that is
// the error.
func (s SearchFS) List(ctx context.Context, dir string, out func([]vfs.Entry)) error {
	q, err := ParseSearchPath(dir)
	if err != nil {
		return err
	}
	report, _ := ctx.Value(searchReportKey{}).(*SearchReport)
	slots := s.Slots
	if slots <= 0 {
		slots = 1
		if v, err := platform.VolumeOf(q.From); err == nil {
			slots = job.DefaultSlots(v.Kind)
		}
	}
	now := filterNow()
	var content *contentScan
	if q.Contains != "" {
		content = &contentScan{
			m:      newContentMatcher(q.Contains, q.Case),
			max:    s.maxContent(),
			report: report,
		}
		content.open, _ = s.Base.(vfs.Opener)
	}

	// Hits wait in pending until a batch is full or the flush timer fires;
	// out is called with mu held, so never at the same time.
	var (
		mu      sync.Mutex
		pending []vfs.Entry
		ended   bool
	)
	flush := func() {
		if len(pending) > 0 && !ended {
			out(pending)
			pending = pending[:0]
		}
	}
	add := func(hits []vfs.Entry) {
		mu.Lock()
		pending = append(pending, hits...)
		if len(pending) >= searchBatch {
			flush()
		}
		mu.Unlock()
	}
	tick := time.NewTicker(searchFlush)
	tickQuit, tickDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(tickDone)
		for {
			select {
			case <-tick.C:
				mu.Lock()
				flush()
				mu.Unlock()
			case <-ctx.Done():
				return
			case <-tickQuit:
				return
			}
		}
	}()

	// The folders to read: a queue shared by the workers; busy counts the
	// folders being read, the search ends when both are empty.
	var (
		qmu   sync.Mutex
		cond  = sync.NewCond(&qmu)
		queue = []string{q.From}
		busy  int
		first = true
		ferr  error // the error of FROM
	)
	work := func() {
		for {
			qmu.Lock()
			for len(queue) == 0 && busy > 0 && ctx.Err() == nil {
				cond.Wait()
			}
			if len(queue) == 0 || ctx.Err() != nil {
				qmu.Unlock()
				cond.Broadcast()
				return
			}
			d := queue[len(queue)-1]
			queue = queue[:len(queue)-1]
			isFrom := first
			first = false
			busy++
			qmu.Unlock()

			sub, err := s.searchDir(ctx, q, d, now, content, add)

			qmu.Lock()
			busy--
			if err != nil && ctx.Err() == nil {
				if isFrom {
					ferr = err
				} else {
					report.skip(d, false, err)
				}
			}
			queue = append(queue, sub...)
			qmu.Unlock()
			cond.Broadcast()
		}
	}
	// A cancel must wake the workers waiting for folders.
	stop := context.AfterFunc(ctx, func() {
		qmu.Lock()
		cond.Broadcast()
		qmu.Unlock()
	})
	var wg sync.WaitGroup
	for range slots {
		wg.Go(work)
	}
	wg.Wait()
	stop()
	tick.Stop()
	mu.Lock()
	if ctx.Err() == nil && ferr == nil {
		flush()
	}
	ended = true // the ticker may still be about to flush
	mu.Unlock()
	close(tickQuit)
	<-tickDone
	if err := ctx.Err(); err != nil {
		return err
	}
	return ferr
}

// searchDir reads the folder d of the search q, passes its hits to add and
// returns its subfolders to search in. With content (CONTAINS) the files
// that meet the criteria are read once the folder is listed.
func (s SearchFS) searchDir(ctx context.Context, q SearchQuery, d string, now int64, content *contentScan, add func([]vfs.Entry)) ([]string, error) {
	var sub []string
	var read []vfs.Entry // files to read (content)
	rel := searchOrigin(q.From, d)
	err := s.Base.List(ctx, d, func(b []vfs.Entry) {
		var hits []vfs.Entry
		for i := range b {
			e := &b[i]
			if !q.Vis.Shows(e) {
				continue
			}
			full := filepath.Join(d, e.Name)
			if e.IsDir() && !e.Has(vfs.AttrLink) {
				sub = append(sub, full)
			}
			if !q.Filter.hit(e, now) {
				continue
			}
			h := *e
			h.Ext = &vfs.EntryExt{Display: e.Name, Origin: rel}
			h.Name = full
			switch {
			case content == nil:
				hits = append(hits, h)
			case content.wants(e):
				read = append(read, h)
			}
		}
		if len(hits) > 0 {
			add(hits)
		}
	})
	for _, h := range read {
		if ctx.Err() != nil {
			break
		}
		if content.holds(ctx, h.Name) {
			add([]vfs.Entry{h})
		}
	}
	return sub, err
}

// contentScan reads files for the text of a search (CONTAINS).
type contentScan struct {
	m      contentMatcher
	max    int64      // the largest file read
	open   vfs.Opener // nil if the provider cannot read files
	report *SearchReport
}

// wants reports whether the content of e is read: files only, no links,
// none larger than max and none whose content is not on the disk (reading
// it would fetch it).
func (c *contentScan) wants(e *vfs.Entry) bool {
	return c.open != nil && !e.IsDir() && !e.Has(vfs.AttrLink) && !e.Has(vfs.AttrOffline) && e.Size <= c.max
}

// holds reports whether the file path contains the text; a file that
// cannot be read goes to the report.
func (c *contentScan) holds(ctx context.Context, path string) bool {
	f, err := c.open.Open(path)
	if err != nil {
		c.report.skip(path, true, err)
		return false
	}
	defer f.Close()
	// Read at most max bytes (and one more to notice a file that grew
	// since it was listed): the size limit holds for what is read.
	r := &countReader{r: io.LimitReader(f, c.max+1)}
	ok, err := c.m.match(ctx, r)
	if err == nil && r.n > c.max {
		err, ok = errGrown, false
	}
	if err != nil {
		if ctx.Err() == nil {
			c.report.skip(path, true, err)
		}
		return false
	}
	return ok
}

// errGrown: a file was larger than the limit when its content was read.
var errGrown = i18n.Errorf("file grew beyond the size limit while searching")

// countReader counts the bytes read through it.
type countReader struct {
	r io.Reader
	n int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// searchOrigin is the folder d relative to from, "" for from itself.
func searchOrigin(from, d string) string {
	r, err := filepath.Rel(from, d)
	if err != nil || r == "." {
		return ""
	}
	return r
}

// Stat returns the hit name (a full path) of the search dir as it is now.
func (s SearchFS) Stat(dir, name string) (vfs.Entry, error) {
	q, err := ParseSearchPath(dir)
	if err != nil {
		return vfs.Entry{}, err
	}
	parent := filepath.Dir(name)
	e, err := s.Base.Stat(parent, filepath.Base(name))
	if err != nil {
		return vfs.Entry{}, err
	}
	e.Ext = &vfs.EntryExt{Display: e.Name, Origin: searchOrigin(q.From, parent)}
	e.Name = name
	return e, nil
}

// searchError describes the failure of the search p (IsSearch; FROM cannot
// be read).
// It reads the disk: not on the UI goroutine.
func searchError(p string, err error) error {
	q, perr := parseSearch(p)
	if perr != nil {
		return i18n.Errorf("Invalid search: %v", perr)
	}
	if platform.IsNetworkError(err) {
		if onServer(q.From) {
			return i18n.Errorf("Cannot search in %s: Server not reachable (%v)", q.From, netReason(err))
		}
		return i18n.Errorf("Cannot search in %s: Drive not connected (%v)", q.From, netReason(err))
	}
	return i18n.Errorf("Cannot search: %v", describeError(q.From, err))
}
