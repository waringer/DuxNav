package app

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/vfs"
)

// FormatSize formats a byte count compactly, e.g. "12.3 MB".
func FormatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n) //i18n:skip a unit
	}
	f := float64(n)
	//i18n:skip units
	for _, u := range []string{"KB", "MB", "GB", "TB"} {
		f /= unit
		if f < unit || u == "TB" {
			return i18n.Decimal(fmt.Sprintf("%.1f", f)) + " " + u
		}
	}
	panic("unreachable")
}

// FormatTime formats a unix timestamp in local time.
func FormatTime(unix int64) string {
	if unix <= 0 {
		return ""
	}
	return time.Unix(unix, 0).Format("02.01.2006 15:04")
}

// FormatTimeAt formats a unix timestamp like FormatTime, in the time zone
// of now. With relative, times of today, yesterday and the day before
// yesterday (calendar days, not spans of 24 hours) show "Today 15:04",
// "Yesterday 15:04" and "2 days ago 15:04" instead of the date.
func FormatTimeAt(unix int64, now time.Time, relative bool) string {
	if unix <= 0 {
		return ""
	}
	t := time.Unix(unix, 0).In(now.Location())
	if relative && !t.After(now) {
		day := startOfDay(t)
		today := startOfDay(now)
		for i, word := range []i18n.Msg{"Today %s", "Yesterday %s", "2 days ago %s"} {
			if day.Equal(today.AddDate(0, 0, -i)) {
				return i18n.Tf(word, t.Format("15:04"))
			}
		}
	}
	return t.Format("02.01.2006 15:04")
}

// NextMidnight returns the start of the day after now, in its time zone.
func NextMidnight(now time.Time) time.Time {
	return startOfDay(now).AddDate(0, 0, 1)
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// TypeName returns a short type description derived from the name.
func TypeName(e *vfs.Entry) string {
	if m := plainType(e); m != "" {
		return i18n.T(m)
	}
	return i18n.Tf("%s File", strings.ToUpper(Extension(e)))
}

// plainType is the type of an entry without an extension to name, "" for
// others.
func plainType(e *vfs.Entry) i18n.Msg {
	switch {
	case e.IsDir() && e.Has(vfs.AttrLink):
		return "Folder Link"
	case e.IsDir():
		return "File Folder"
	case Extension(e) == "":
		return "File"
	}
	return ""
}

// Extension returns the extension of a file without the dot; empty for
// folders and names without one (".gitignore" and "a." have none).
func Extension(e *vfs.Entry) string {
	if e.IsDir() {
		return ""
	}
	name := e.DisplayName()
	ext := filepath.Ext(name)
	if ext == "" || ext == name {
		return ""
	}
	return ext[1:]
}

// AttrString renders attributes as fixed-width flags, e.g. "-h-a-".
func AttrString(a vfs.Attr) string {
	flags := [...]struct {
		attr vfs.Attr
		c    byte
	}{
		{vfs.AttrReadOnly, 'r'},
		{vfs.AttrHidden, 'h'},
		{vfs.AttrSystem, 's'},
		{vfs.AttrArchive, 'a'},
		{vfs.AttrLink, 'l'},
	}
	var b [len(flags)]byte
	for i, f := range flags {
		b[i] = '-'
		if a&f.attr != 0 {
			b[i] = f.c
		}
	}
	return string(b[:])
}
