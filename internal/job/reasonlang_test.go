package job

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/waringer/DuxNav/internal/i18n"
	"github.com/waringer/DuxNav/internal/platform"
)

// inGerman is the text of err with German as the language of the interface.
func inGerman(t *testing.T, err error) string {
	t.Helper()
	c, _, lerr := i18n.Load("de", nil)
	if lerr != nil {
		t.Fatal(lerr)
	}
	i18n.Use(c)
	defer i18n.Use(nil)
	return i18n.ErrText(err)
}

// checkReason compares the English and the German text of err. ErrText says
// in English the same as Error.
func checkReason(t *testing.T, err error, en, de string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error, want %q", en)
		return
	}
	if err.Error() != en || i18n.ErrText(err) != en {
		t.Errorf("%q, shown %q, want %q", err.Error(), i18n.ErrText(err), en)
	}
	if got := inGerman(t, err); got != de {
		t.Errorf("German: %q, want %q", got, de)
	}
}

func TestReasons(t *testing.T) {
	for _, c := range []struct {
		err    error
		en, de string
	}{
		{errIntoItself, "cannot copy or move a folder into itself", "ein Ordner kann nicht in sich selbst kopiert oder verschoben werden"},
		{errDriveRoot, "cannot copy, move or delete a whole drive", "ein ganzes Laufwerk kann nicht kopiert, verschoben oder gelöscht werden"},
		{errUnsupported, "not supported on this system", "auf diesem System nicht unterstützt"},
		{errTypeClash, "a file and a folder of the same name", "eine Datei und ein Ordner mit demselben Namen"},
		{errNotInBin, "no longer in the recycle bin", "nicht mehr im Papierkorb"},
		{errHardLinkDir, "cannot create a hard link to a folder", "Hardlinks auf Ordner sind nicht möglich"},
		{errHardLinkVol, "hard links only work within one drive", "Hardlinks gehen nur innerhalb eines Laufwerks"},
		{errJunctionFile, "junctions only point to folders", "Junctions zeigen nur auf Ordner"},
		{errJunctionNet, "junctions cannot point to a network folder", "Junctions können nicht auf einen Netzwerkordner zeigen"},
		{errSameFile, "source and target are the same file", "Quelle und Ziel sind dieselbe Datei"},
		{errSameFolder, "source and target are the same folder", "Quelle und Ziel sind derselbe Ordner"},
		{errSourceChanged, "source changed since the copy started; it was kept", "die Quelle wurde seit Beginn des Kopierens geändert; sie wurde behalten"},
		{errChangedSince, "changed since the job", "seit dem Job geändert"},
		{ErrRolledBack, "nothing was renamed: the other names were restored", "nichts wurde umbenannt: die anderen Namen wurden wiederhergestellt"},
		{errStillDenied, "access is still denied, by another entry, a folder above or the network share; nothing was changed",
			"der Zugriff ist weiter verweigert, durch einen anderen Eintrag, einen übergeordneten Ordner oder die Netzwerkfreigabe; es wurde nichts geändert"},
	} {
		checkReason(t, c.err, c.en, c.de)
	}
}

// onlyError returns the reason of the only error of a job.
func onlyError(t *testing.T, i Info) error {
	t.Helper()
	if len(i.Errors) != 1 {
		t.Fatalf("errors %v, want one", i.Errors)
	}
	return i.Errors[0].Err
}

// The reasons a job puts together have a translation as a whole, with that
// of the error in them.
func TestReasonsPutTogether(t *testing.T) {
	busy := &os.PathError{Op: "open", Path: "x", Err: os.ErrPermission}
	const busyEn, busyDe = "open x: permission denied", "x kann nicht geöffnet werden: Zugriff verweigert"

	t.Run("panic", func(t *testing.T) {
		src := filepath.Join(t.TempDir(), "boom")
		write(t, src, "x")
		i := run(t, newQueue(t, Config{FS: panicFS{}}), Spec{Kind: Delete, Sources: []string{src}})
		checkReason(t, onlyError(t, i), "internal error: remove "+src, "interner Fehler: remove "+src)
	})
	t.Run("names", func(t *testing.T) {
		i := run(t, newQueue(t, Config{}), bulkSpec(t.TempDir(), []string{"a", "b"}, []string{"c"}))
		checkReason(t, onlyError(t, i), "bulk rename: as many names as sources needed", "Umbenennen mehrerer Einträge: Es müssen so viele Namen wie Quellen sein")
	})
	t.Run("no temporary name", func(t *testing.T) {
		defer func(f func() string) { tempName = f }(tempName)
		tempName = func() string { return "taken" }
		dir := t.TempDir()
		files(t, dir, "a", "b", "taken")
		i := run(t, newQueue(t, Config{}), bulkSpec(dir, []string{"a", "b"}, []string{"b", "a"}))
		checkReason(t, onlyError(t, i), "no free temporary name in "+dir, "in "+dir+" ist kein vorläufiger Name frei")
	})
	t.Run("roll back", func(t *testing.T) {
		dir := t.TempDir()
		files(t, dir, "a", "b", "y")
		fsys := &bulkFS{fail: func(from, to string) error {
			if from == "x" && to == "a" {
				return busy
			}
			return nil
		}}
		i := run(t, newQueue(t, Config{FS: fsys}), bulkSpec(dir, []string{"a", "b"}, []string{"x", "y"}))
		if len(i.Errors) != 2 {
			t.Fatalf("errors %v", i.Errors)
		}
		err := i.Errors[1].Err
		if !errors.Is(err, os.ErrPermission) {
			t.Errorf("%v is not ErrPermission", err)
		}
		checkReason(t, err, "could not restore the name a: "+busyEn, "der Name a konnte nicht wiederhergestellt werden: "+busyDe)
	})
	t.Run("into", func(t *testing.T) {
		root := t.TempDir()
		a, dst := filepath.Join(root, "a"), filepath.Join(root, "dst")
		write(t, filepath.Join(a, "x.txt"), "x")
		os.Mkdir(dst, 0o755)
		i := run(t, newQueue(t, Config{FinalPath: fakeFinal("", "", a, busy)}), Spec{Kind: Copy, Sources: []string{a}, Dest: dst})
		err := onlyError(t, i)
		if !errors.Is(err, os.ErrPermission) {
			t.Errorf("%v is not ErrPermission", err)
		}
		checkReason(t, err, "cannot check whether the target lies inside the folder: "+busyEn,
			"es lässt sich nicht prüfen, ob das Ziel in dem Ordner liegt: "+busyDe)
	})
	t.Run("source unchecked", func(t *testing.T) {
		var copied bool
		root := t.TempDir()
		src, dest := filepath.Join(root, "a", "x.txt"), filepath.Join(root, "b")
		write(t, src, "data")
		os.MkdirAll(dest, 0o755)
		i := run(t, newQueue(t, Config{FS: noStatFS{copied: &copied}, Volume: byTop(root), Stamp: noStamp}), Spec{Kind: Move, Sources: []string{src}, Dest: dest})
		err := onlyError(t, i)
		if !errors.Is(err, errSourceUnchecked) || errors.Is(err, os.ErrPermission) {
			t.Errorf("%v is not errSourceUnchecked alone", err)
		}
		checkReason(t, err, "cannot tell whether the source changed since the copy started; it was kept: permission denied",
			"es lässt sich nicht feststellen, ob die Quelle seit Beginn des Kopierens geändert wurde; sie wurde behalten: Zugriff verweigert")
	})
	t.Run("grant", func(t *testing.T) {
		s := &grantState{owner: true, denied: true, setErr: busy}
		i := runSkip(t, grantQueue(t, s, nil), tempGrant(t))
		const en = "access is still denied, by another entry, a folder above or the network share"
		const de = "der Zugriff ist weiter verweigert, durch einen anderen Eintrag, einen übergeordneten Ordner oder die Netzwerkfreigabe"
		checkReason(t, onlyError(t, i), en+", and the new right could not be removed: "+busyEn,
			de+", und das neue Recht konnte nicht entfernt werden: "+busyDe)

		s = &grantState{owner: true, rights: "own,", lateErr: os.ErrInvalid, setErr: busy}
		i = runSkip(t, grantQueue(t, s, nil), tempGrant(t))
		checkReason(t, onlyError(t, i), "invalid argument, and the new access right could not be removed: "+busyEn,
			"ungültiges Argument, und das neue Zugriffsrecht konnte nicht entfernt werden: "+busyDe)
	})
}

// Both parts of the question whether source and target are one file are
// translated.
func TestReasonMaybeSame(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "a", "x"), filepath.Join(root, "b", "x")
	write(t, src, "data")
	write(t, dst, "data")
	at := time.Unix(1e9, 0)
	os.Chtimes(src, at, at)
	os.Chtimes(dst, at, at)
	odd := os.ErrPermission
	q := newQueue(t, Config{FinalPath: func(string) (string, error) { return "", odd }, FileID: func(string) (platform.FileIdentity, uint32, error) { return platform.FileIdentity{}, 0, odd }})
	id := q.Add(withAsk(Spec{Kind: Copy, Sources: []string{src}, Dest: filepath.Dir(dst), Policy: Overwrite}))
	err := failure(t, q, id).Err
	q.Answer(id, SkipError)
	wait(t, q, id)
	if !errors.Is(err, ErrMaybeSame) || !errors.Is(err, odd) {
		t.Errorf("%v lost what it is", err)
	}
	checkReason(t, err, ErrMaybeSame.Error()+": permission denied", inGerman(t, ErrMaybeSame)+": Zugriff verweigert")
}
