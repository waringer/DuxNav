package ui

import (
	"slices"
	"strings"
	"sync"

	"github.com/waringer/DuxNav/internal/i18n"
)

// defTextKey is a text or tip of the default toolbars with the command
// lines it stands for; none for a button that is only a menu.
type defTextKey struct{ text, lines string }

// defText is what is shown for a defTextKey.
type defText struct {
	msg i18n.Msg
	// entries are the command lines in the menu of a button without
	// commands of its own.
	entries []string
}

// defTexts are the texts to translate of the default toolbars.
type defTexts struct{ texts, tips map[defTextKey]defText }

// defaultTexts returns the texts of the default toolbars.
var defaultTexts = sync.OnceValue(func() defTexts {
	d := defTexts{map[defTextKey]defText{}, map[defTextKey]defText{}}
	var add func(bs []defButton)
	add = func(bs []defButton) {
		for _, b := range bs {
			t := defText{}
			if len(b.Command) == 0 {
				for _, it := range b.Menu {
					if len(it.Command) > 0 {
						t.entries = append(t.entries, linesKey(it.Command))
					}
				}
			}
			if b.Text != "" {
				t.msg = b.Text
				d.texts[defTextKey{english(b.Text), linesKey(b.Command)}] = t
			}
			if b.Tip != "" {
				t.msg = b.Tip
				d.tips[defTextKey{english(b.Tip), linesKey(b.Command)}] = t
			}
			add(b.Menu)
		}
	}
	add(filesBar())
	add(viewBar())
	add(toolsBar())
	return d
})

// linesKey returns c as one string.
func linesKey(c cmdLines) string {
	if len(c) == 1 { // most of them, in every frame
		return c[0]
	}
	return strings.Join(c, "\n")
}

// shownDefault returns text, the text or tip of b, as the window shows it:
// in the language of the interface if it is the one of a default toolbar,
// in defs, for the same command; else it is the user's and stays. The menu
// of a button without a command must have an entry of the default one.
func shownDefault(defs map[defTextKey]defText, b toolButton, text string) string {
	if text == "" {
		return ""
	}
	t, ok := defs[defTextKey{text, linesKey(b.Command)}]
	if !ok || len(b.Command) == 0 && !slices.ContainsFunc(b.Menu, func(it toolButton) bool {
		return slices.Contains(t.entries, linesKey(it.Command))
	}) {
		return text
	}
	return i18n.T(t.msg)
}

// shownText returns the text of b as the window shows it.
func shownText(b toolButton) string { return shownDefault(defaultTexts().texts, b, b.Text) }

// shownTip returns the tip of b as the window shows it.
func shownTip(b toolButton) string { return shownDefault(defaultTexts().tips, b, b.Tip) }

// shownLabel is label as the window shows it.
func shownLabel(b toolButton) string {
	switch {
	case b.Text != "":
		return shownText(b)
	case b.Tip != "":
		return shownTip(b)
	}
	return b.labelIn(i18n.T)
}

// englishTexts returns the texts of ms as they stand in the source.
func englishTexts(ms []i18n.Msg) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = english(m)
	}
	return out
}
