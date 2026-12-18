package config

import (
	"strings"
	"testing"
)

// oneMigration renames "title" to "name", like a real migration that
// writes into the decoded map.
var oneMigration = []Migration{func(m map[string]any) error {
	m["name"] = m["title"]
	delete(m, "title")
	return nil
}}

// TestDecodeBadVersion: null, no object and versions that are no whole
// number ≥ 0 are errors, not a panic or a silent version 0.
func TestDecodeBadVersion(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`null`, "not an object"},
		{`{"version": -1}`, "whole number"},
		{`{"version": 1.9}`, "whole number"},
		{`{"version": "1"}`, "whole number"},
		{`{"version": null}`, "whole number"},
		{`{"version": 1e30}`, "whole number"},
		{`[]`, "parse"},
		{`"x"`, "parse"},
	} {
		var s sample
		err := Decode([]byte(c.src), &s, oneMigration)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want %q", c.src, err, c.want)
		}
	}
	for _, c := range []struct {
		src  string
		name string
	}{
		{`{"title": "a"}`, "a"},
		{`{"version": 0, "title": "b"}`, "b"},
		{`{"version": 1, "name": "c"}`, "c"},
	} {
		var s sample
		if err := Decode([]byte(c.src), &s, oneMigration); err != nil || s.Name != c.name || s.Version != 1 {
			t.Errorf("%s: %+v, %v", c.src, s, err)
		}
	}
}

// FuzzDecode: no input makes decode panic. go test runs the seeds only.
func FuzzDecode(f *testing.F) {
	for _, s := range []string{
		`null`, `{}`, `[]`, `{"version": -1}`, `{"version": 1.5}`,
		`{"version": "1"}`, `{"version": 9}`, `{"title": "x", /* c */ "tags": ["a",],}`,
		`{"version": 1, "name": 3}`, `{"version": 1e300}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		var s sample
		_ = Decode(data, &s, oneMigration)
		var m map[string]any
		_ = Decode(data, &m, nil)
	})
}
