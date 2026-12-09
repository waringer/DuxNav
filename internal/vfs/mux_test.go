package vfs

import (
	"context"
	"errors"
	"testing"
)

type namedFS struct{ name string }

func (f namedFS) List(_ context.Context, _ string, out func([]Entry)) error {
	out([]Entry{{Name: f.name}})
	return nil
}

func (f namedFS) Stat(_, _ string) (Entry, error) { return Entry{Name: f.name}, nil }

type watchFS struct{ namedFS }

func (watchFS) Watch(context.Context, string, func(Changes)) error { return nil }

func TestMux(t *testing.T) {
	const bin = "::{BIN}"
	m := Mux{Default: watchFS{namedFS{"local"}}, Routes: map[string]Provider{bin: namedFS{"bin"}}}
	cases := []struct{ dir, want string }{
		{`C:\`, "local"},
		{bin, "bin"},
		{"::{bin}", "bin"},
		{bin + `\x`, "bin"},
		{bin + "x", "local"},
		{"::{BI", "local"},
		{"", "local"},
	}
	for _, c := range cases {
		var got string
		if err := m.List(context.Background(), c.dir, func(b []Entry) { got = b[0].Name }); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("List(%q) went to %q, want %q", c.dir, got, c.want)
		}
		if e, _ := m.Stat(c.dir, "n"); e.Name != c.want {
			t.Errorf("Stat(%q) went to %q, want %q", c.dir, e.Name, c.want)
		}
	}
	if err := m.Watch(context.Background(), `C:\`, nil); err != nil {
		t.Errorf("Watch local: %v", err)
	}
	if err := m.Watch(context.Background(), bin, nil); !errors.Is(err, ErrUnsupported) {
		t.Errorf("Watch bin: %v, want ErrUnsupported", err)
	}
	if _, err := m.HasSubdirs(context.Background(), `C:\`); !errors.Is(err, ErrUnsupported) {
		t.Errorf("HasSubdirs without prober: %v, want ErrUnsupported", err)
	}
}

func TestDisplayName(t *testing.T) {
	e := Entry{Name: `C:\$Recycle.Bin\S-1\$RAB12.txt`}
	if got := e.DisplayName(); got != e.Name {
		t.Errorf("no Ext: %q", got)
	}
	e.Ext = &EntryExt{Display: "a.txt"}
	if got := e.DisplayName(); got != "a.txt" {
		t.Errorf("with Ext: %q", got)
	}
}
