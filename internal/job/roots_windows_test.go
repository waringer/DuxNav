package job

import (
	"fmt"
	"testing"
)

func TestSpecRoots(t *testing.T) {
	for _, c := range []struct {
		name string
		spec Spec
		want string
	}{
		{"copy", Spec{Kind: Copy, Sources: []string{`C:\src\a`, `C:\src\b`}, Dest: `D:\dst`},
			`[D:\dst C:\src\a C:\src\b]`},
		{"copy from a drive root", Spec{Kind: Copy, Sources: []string{`C:\a`}, Dest: `D:\dst`},
			`[D:\dst C:\a]`},
		{"copy of a share's entry", Spec{Kind: Copy, Sources: []string{`\\srv\sh\a`}, Dest: `D:\dst`},
			`[D:\dst \\srv\sh\a]`},
		{"rename below a drive root", Spec{Kind: Rename, Sources: []string{`C:\a`}, Names: []string{"b"}},
			`[C:\a C:\]`},
		{"bulk rename", Spec{Kind: BulkRename, Sources: []string{`C:\d\a`, `C:\d\b`}, Names: []string{"b", "a"}},
			`[C:\d\a C:\d C:\d\b]`},
		{"retry with items", Spec{Kind: Move, Items: []Item{{Src: `C:\s\a`, Dst: `D:\t\a`}}, Dest: `D:\t`},
			`[D:\t C:\s\a D:\t\a]`},
		{"undo", Spec{Kind: Undo, Undo: []UndoStep{{Op: UndoRestore, From: `C:\d\a`, To: `C:\$Recycle.Bin\S-1\$Rabc`}}},
			`[C:\d\a C:\d C:\$Recycle.Bin\S-1\$Rabc C:\$Recycle.Bin\S-1]`},
		{"staged", Spec{Kind: Move, Sources: []string{`C:\st\a`}, Staged: `C:\st`, Origins: []string{`E:\o\a`}, Dest: `D:\t`},
			`[D:\t C:\st C:\st\a]`},
		{"same path twice", Spec{Kind: Delete, Sources: []string{`C:\d\a`, `c:\D\A`}},
			`[C:\d\a]`},
		{"delete in the recycle bin", Spec{Kind: Delete, Bin: true, Sources: []string{`C:\b\$Rabc.txt`}},
			`[C:\b\$Rabc.txt C:\b\$Iabc.txt]`},
		{"recycle", Spec{Kind: Recycle, Sources: []string{`C:\d\a`}},
			`[C:\d\a C:\d]`},
	} {
		if got := fmt.Sprint(c.spec.roots()); got != c.want {
			t.Errorf("%s: roots %s, want %s", c.name, got, c.want)
		}
	}
}
