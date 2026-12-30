package ui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/waringer/DuxNav/internal/app"
	"github.com/waringer/DuxNav/internal/i18n"
)

// The options of the settings of the panel "Settings" (settingDefs) that are
// made up from numbers, and what its fields take.

// freeSpaceLabels are the labels of app.FreeSpaceValues.
var freeSpaceLabels = []i18n.Msg{"Never", "Every 5 seconds", "Every 10 seconds", "Every 30 seconds", "Every minute", "Every 5 minutes"}

// errFolderField is the fieldHint of a folder.
var errFolderField = i18n.Errorf("Enter a folder without control characters, or nothing for the default.")

// inFile is the label of a value of the file that is none of the options.
func inFile(label string) string { return label + " (" + app.SettingsFile + ")" }

// thumbSizeSteps are the values of thumbnails.cacheSize in the panel (MB).
var thumbSizeSteps = []int{128, 256, app.DefaultThumbCacheSize, 1024, 4096}

// thumbSizeOptions are the options of thumbnails.cacheSize: the steps and
// a value of the file that is none of these.
func thumbSizeOptions(s *app.Settings) (values, labels []string) {
	for _, n := range thumbSizeSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, mbLabel(n))
	}
	if n := s.Thumbnails.CacheSizeOf(); !slices.Contains(values, strconv.Itoa(n)) {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, inFile(mbLabel(n)))
	}
	return values, labels
}

// viewerLimitSteps are the values of viewer.textLimit in the panel (KB).
var viewerLimitSteps = []int{256, app.DefaultViewerTextLimit, 4096, 16384}

// viewerLimitOptions are the options of viewer.textLimit: the steps and a
// value of the file that is none of these.
func viewerLimitOptions(s *app.Settings) (values, labels []string) {
	for _, n := range viewerLimitSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, kbLabel(n))
	}
	if n := s.Viewer.TextLimitOf(); !slices.Contains(values, strconv.Itoa(n)) {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, inFile(kbLabel(n)))
	}
	return values, labels
}

// kbLabel shows n KB as KB or, in whole MB, as MB.
func kbLabel(n int) string {
	if n%1024 == 0 {
		return mbLabel(n / 1024)
	}
	//i18n:skip a unit
	return fmt.Sprintf("%d KB", n)
}

// mbLabel shows n MB.
func mbLabel(n int) string {
	//i18n:skip a unit
	return fmt.Sprintf("%d MB", n)
}

// ptLabel shows a font size.
func ptLabel(n int) string {
	//i18n:skip a unit
	return fmt.Sprintf("%d pt", n)
}

// freeFolder takes a folder typed into a field: trimmed, without control
// characters; "" is the default. Whether it can be used shows when it is
// applied (on its own goroutine).
func freeFolder(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if strings.ContainsFunc(v, unicode.IsControl) {
		return "", false
	}
	return v, true
}

// freeInt returns a settingDef.free that takes whole numbers from lo to hi
// (no upper limit if hi < lo).
func freeInt(lo, hi int) func(string) (string, bool) {
	return func(v string) (string, bool) {
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || hi >= lo && n > hi {
			return "", false
		}
		return strconv.Itoa(n), true
	}
}

// fontSizeSteps are the values of appearance.fontSize in the panel.
var fontSizeSteps = []int{10, 11, 12, app.DefaultFontSize, 14, 15, 16, 18, 20, 24}

// fontSizeOptions are the options of appearance.fontSize: the steps and a
// size of the file that is none of these.
func fontSizeOptions(s *app.Settings) (values, labels []string) {
	for _, n := range fontSizeSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, ptLabel(n))
	}
	n, _ := s.Appearance.FontSizeOf()
	if v := strconv.Itoa(n); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, inFile(ptLabel(n)))
	}
	return values, labels
}

// searchMaxSteps are the values of tabs.searchMaxFileSize in the panel, in
// MB.
var searchMaxSteps = []int{1, 16, app.DefaultSearchMaxFileSize, 256, 1024}

// searchMaxOptions are the options of tabs.searchMaxFileSize: the steps
// and a value of the file that is none of these.
func searchMaxOptions(s *app.Settings) (values, labels []string) {
	for _, n := range searchMaxSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, mbLabel(n))
	}
	if n := s.Tabs.SearchMaxFileMB(); !slices.Contains(values, strconv.Itoa(n)) {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, inFile(mbLabel(n)))
	}
	return values, labels
}

// applyElevatedIdle passes jobs.elevatedIdle to the elevated helper (read
// at the end of each job that used it).
func applyElevatedIdle(u *Window) {
	u.jobs.elevIdle.Store(int64(u.settings.Jobs.ElevatedIdleOf()))
}

// applySearchMax passes tabs.searchMaxFileSize to the searches.
func applySearchMax(u *Window) {
	u.searchMax.Store(int64(u.settings.Tabs.SearchMaxFileMB()) << 20)
}

// runEachAskSteps are the values of lister.runEachAsk in the panel besides
// never (0).
var runEachAskSteps = []int{2, 5, app.DefaultRunEachAsk, 25, 100}

// runEachAskOptions are the options of lister.runEachAsk: never, the
// steps and a value of the file that is none of these.
func runEachAskOptions(s *app.Settings) (values, labels []string) {
	from := func(n int) string { return i18n.N(n, "From %d file", "From %d files", n) }
	values, labels = []string{"0"}, []string{i18n.T("Never")}
	for _, n := range runEachAskSteps {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, from(n))
	}
	if n := s.Lister.RunEachAskFrom(); !slices.Contains(values, strconv.Itoa(n)) {
		values = append(values, strconv.Itoa(n))
		labels = append(labels, inFile(from(n)))
	}
	return values, labels
}

// valueIndex returns the index of the current value of d in s; an unknown
// value counts as the first (the default).
func (d settingDef) valueIndex(s *app.Settings) int {
	values, _ := d.choices(s)
	return max(slices.Index(values, d.get(s)), 0)
}

// choices returns the values of the options of d in s and their labels as
// the window shows them.
func (d settingDef) choices(s *app.Settings) (values, labels []string) {
	if d.options != nil {
		return d.options(s)
	}
	labels = make([]string, len(d.labels))
	for i, l := range d.labels {
		labels[i] = i18n.T(l)
	}
	return d.values, labels
}

// aliasesOf returns the further names of values, nil if d has none.
func (d settingDef) aliasesOf(values []string) []string {
	if d.alias == nil {
		return nil
	}
	out := make([]string, len(values))
	for i, v := range values {
		out[i] = d.alias(v)
	}
	return out
}

// Values of the setting lister.slowClick in the panel: off (0), time
// windows in milliseconds and no limit (null in the file).
//
//i18n:skip a value, not shown
const slowClickNoLimit = "nolimit"

var slowClickSteps = []struct {
	ms    int
	label i18n.Msg
}{{1000, "Within 1 second"}, {2500, "Within 2.5 seconds"}, {5000, "Within 5 seconds"}}

// slowClickOptions are the options of lister.slowClick: off, the steps, no
// limit and a value of the file that is none of these.
func slowClickOptions(s *app.Settings) (values, labels []string) {
	values, labels = []string{"0"}, []string{i18n.T("Off")}
	for _, st := range slowClickSteps {
		values = append(values, strconv.Itoa(st.ms))
		labels = append(labels, i18n.T(st.label))
	}
	values = append(values, slowClickNoLimit)
	labels = append(labels, i18n.T("No time limit (like Explorer)"))
	if v := slowClickValue(s); !slices.Contains(values, v) {
		values = append(values, v)
		labels = append(labels, inFile(i18n.Tf("Within %s ms", v)))
	}
	return values, labels
}

// slowClickValue is lister.slowClick of s as a value of the panel.
func slowClickValue(s *app.Settings) string {
	switch p := s.Lister.SlowClick; {
	case p == nil:
		return slowClickNoLimit
	case *p <= 0:
		return "0"
	default:
		return strconv.Itoa(*p)
	}
}

// slowWindow is the time window of a slow click in the lists
// (ColumnList.SlowWindow).
func (u *Window) slowWindow() time.Duration {
	return u.settings.Lister.SlowClickWindow()
}
