package rename

import "testing"

func TestCase(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stem, ext CaseMode
		dir       bool
		in, want  string
	}{
		{"keep", CaseKeep, CaseKeep, false, "aB.TxT", "aB.TxT"},
		{"lower", CaseLower, CaseKeep, false, "AbC.TXT", "abc.TXT"},
		{"upper", CaseUpper, CaseKeep, false, "aBc.txt", "ABC.txt"},
		{"ext lower", CaseKeep, CaseLower, false, "AbC.JPG", "AbC.jpg"},
		{"ext upper", CaseKeep, CaseUpper, false, "AbC.jpg", "AbC.JPG"},
		{"words", CaseWords, CaseLower, false, "my_file-name (draft).TXT", "My_File-Name (Draft).txt"},
		{"words rest lower", CaseWords, CaseKeep, false, "hELLO wORLD.txt", "Hello World.txt"},
		{"words apostrophe", CaseWords, CaseKeep, false, "don't stop.txt", "Don't Stop.txt"},
		{"words typographic apostrophe", CaseWords, CaseKeep, false, "don’t.txt", "Don’t.txt"},
		{"words quoted", CaseWords, CaseKeep, false, "'quoted' x.txt", "'Quoted' X.txt"},
		{"words digit", CaseWords, CaseKeep, false, "the 2ND take.txt", "The 2nd Take.txt"},
		{"words dots", CaseWords, CaseKeep, false, "a.b.c.txt", "A.B.C.txt"},
		{"words umlaut", CaseWords, CaseKeep, false, "äpfel ÜBER öl.txt", "Äpfel Über Öl.txt"},
		{"sentence", CaseSentence, CaseLower, false, "my_file-name (DRAFT).TXT", "My_file-name (draft).txt"},
		{"sentence leading", CaseSentence, CaseKeep, false, "12 - HELLO World.txt", "12 - Hello world.txt"},
		{"sharp s", CaseUpper, CaseKeep, false, "straße.txt", "STRAßE.txt"},
		{"sharp s lower", CaseLower, CaseKeep, false, "STRAßE.txt", "straße.txt"},
		{"folder", CaseUpper, CaseLower, true, "ab.CD", "AB.CD"},
		{"dotfile", CaseUpper, CaseLower, false, ".gitignore", ".GITIGNORE"},
	} {
		s, err := NewCase(tc.stem, tc.ext)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		c := Ctx{Item: Item{Name: tc.in, Dir: tc.dir}}
		if got := s.Apply(&c, tc.in); got != tc.want {
			t.Errorf("%s: %q → %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
	if _, err := NewCase(CaseSentence+1, CaseKeep); err == nil {
		t.Error("unknown case of the name accepted")
	}
	if _, err := NewCase(CaseKeep, CaseWords); err == nil {
		t.Error("words for the extension accepted")
	}
}
