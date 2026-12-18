package shellreg

import (
	"reflect"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func setDWord(t *testing.T, path, name string, v uint32) {
	t.Helper()
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	if err := k.SetDWordValue(name, v); err != nil {
		t.Fatal(err)
	}
}

// TestHooks: ShellExecute hooks count only while the policy enables them;
// a hook names its DLL, or its class id when the class is missing.
func TestHooks(t *testing.T) {
	c := testClasses(t)
	c.Software = c.Root
	hooks := func() []string {
		t.Helper()
		h, err := c.Hooks()
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	if h := hooks(); h != nil {
		t.Fatalf("nothing registered: %v", h)
	}
	const opus, other = "{3CF9ECE0-1A9F-11d2-8C73-00C06C2005DE}", "{00000000-1111-2222-3333-444444444444}"
	for _, id := range []string{opus, other} {
		if err := setString(c.Software+hooksKey, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := setString(c.Software+`\Classes\CLSID\`+opus+`\InprocServer32`, "", `C:\Opus\dopuslib.dll`); err != nil {
		t.Fatal(err)
	}
	if h := hooks(); h != nil {
		t.Fatalf("hooks without the policy: %v", h)
	}
	setDWord(t, c.Software+policyKey, hooksOn, 0)
	if h := hooks(); h != nil {
		t.Fatalf("hooks with the policy off: %v", h)
	}
	setDWord(t, c.Software+policyKey, hooksOn, 1)
	if h, want := hooks(), []string{`C:\Opus\dopuslib.dll`, other}; !reflect.DeepEqual(h, want) {
		t.Fatalf("hooks %v, want %v", h, want)
	}
}
