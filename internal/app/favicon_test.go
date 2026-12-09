package app

import "testing"

func TestFileIconFormat(t *testing.T) {
	const root = `C:\Windows`
	for _, c := range []struct {
		file  string
		index int
		icon  string
	}{
		{`C:\Windows\System32\imageres.dll`, 3, `%SystemRoot%\System32\imageres.dll,3`},
		{`c:\windows\system32\shell32.dll`, 0, `%SystemRoot%\system32\shell32.dll,0`},
		{`C:\WindowsApps\x.exe`, 1, `C:\WindowsApps\x.exe,1`}, // not inside the root
		{`D:\Icons\a,b.ico`, 0, `D:\Icons\a,b.ico,0`},         // a comma in the name
		{`\\srv\share\app.exe`, 12, `\\srv\share\app.exe,12`},
	} {
		got := fileIcon(c.file, c.index, root)
		if got != c.icon {
			t.Errorf("fileIcon(%q, %d) = %q; want %q", c.file, c.index, got, c.icon)
		}
		file, index, ok := parseFileIcon(got, root)
		if !ok || index != c.index || file != root+c.file[len(root):] && file != c.file {
			t.Errorf("parseFileIcon(%q) = %q, %d, %v", got, file, index, ok)
		}
	}
	if file, _, ok := parseFileIcon(`%systemroot%\a.dll,2`, `D:\Win\`); !ok || file != `D:\Win\a.dll` {
		t.Errorf("lower-case variable: %q %v", file, ok)
	}
	for _, icon := range []string{"", "tabler:home", "tabler:a,1", `C:\a.dll`, `C:\a.dll,`, `C:\a.dll,-1`, `C:\a.dll,x`, ",3"} {
		if f, i, ok := parseFileIcon(icon, root); ok {
			t.Errorf("parseFileIcon(%q) = %q, %d", icon, f, i)
		}
	}
	if _, _, ok := parseFileIcon(`%SystemRoot%\a.dll,0`, ""); ok {
		t.Error("%SystemRoot% without a root parsed")
	}
}
