package ui

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	"github.com/waringer/DuxNav/internal/config"
)

// toolbarMigrations of toolbars.json; version 1 is the first.
var toolbarMigrations = []config.Migration{
	func(map[string]any) error { return nil },
	referToDefaults,
}

// copiedDefaults are the buttons of the default toolbars that files of
// version 1 hold as a copy, by copyKey, with the default toolbar they are
// from. The list is complete: since version 2 a file only refers to a
// default toolbar, so later changes of the defaults do not belong here.
var copiedDefaults = map[string]string{
	"4c2884a6be539c24de3307a033887416afddd0bb4cc9d5b62bb014076466e55a": "files",
	"2f2db412924e08184656fcbf7a78418c1c4439a40f637e2c3bee20bb92d245f9": "view", // F9c, without "Power"
	"2ee9639583d90f1a60025745ea6deb834be4146e7c9bce146a6960a2bc664d74": "view", // M10d1
	"a09c242ba4f702790b5b4d9d01439c636f80e2fe9b313b3c9948c90df37bc238": "tools",
}

// copyKey returns the key of buttons, as decoded from JSON, in
// copiedDefaults; "" for none.
func copyKey(buttons any) string {
	data, err := json.Marshal(buttons)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// referToDefaults migrates toolbars.json to version 2: a toolbar with an
// unchanged copy of the buttons of a default toolbar refers to it instead,
// so that it gets the buttons of today. What cannot be read stays for
// parseToolbars to report.
func referToDefaults(m map[string]any) error {
	bars, _ := m["toolbars"].([]any)
	for _, b := range bars {
		tb, ok := b.(map[string]any)
		if !ok || tb["buttons"] == nil {
			continue
		}
		if _, ok := tb["default"]; ok {
			continue
		}
		if name := copiedDefaults[copyKey(tb["buttons"])]; name != "" {
			delete(tb, "buttons")
			tb["default"] = name
		}
	}
	return nil
}
