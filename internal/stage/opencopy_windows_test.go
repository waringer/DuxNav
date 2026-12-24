package stage

import (
	"os"
	"testing"
	"time"
)

// The copy keeps the mark of a downloaded file, and its time all the same.
func TestOpenCopyZone(t *testing.T) {
	fakeTemp(t)
	src := source("a.docx", "x")
	src.Zone = []byte("[ZoneTransfer]\r\nZoneId=3\r\n")
	p, err := OpenCopy(t.Context(), src, noProgress)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(p + ":Zone.Identifier"); err != nil || string(b) != string(src.Zone) {
		t.Errorf("mark %q, %v", b, err)
	}
	if fi, err := os.Stat(p); err != nil || !fi.ModTime().Equal(time.Unix(1e9, 0)) || fi.Mode().Perm()&0o222 != 0 {
		t.Errorf("%v, %v", fi, err)
	}
	p, err = OpenCopy(t.Context(), source("b.docx", "x"), noProgress)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(p + ":Zone.Identifier"); !os.IsNotExist(err) {
		t.Errorf("a mark without one: %v", err)
	}
}
