package i18n

import (
	"strings"
	"unicode/utf8"
)

// PseudoTag is a language for tests: English with accents, in brackets and
// about 40 % longer. It shows what is not translated and what lacks space.
const PseudoTag = "x-pseudo"

var accents = strings.NewReplacer(
	"A", "Å", "C", "Ç", "D", "Ð", "E", "É", "I", "Î", "N", "Ñ", "O", "Ö", "S", "Š", "U", "Û", "Y", "Ý", "Z", "Ž",
	"a", "å", "c", "ç", "e", "é", "i", "î", "n", "ñ", "o", "ö", "s", "š", "u", "û", "y", "ý", "z", "ž",
)

// pseudo returns text in the language for tests. Placeholders stay, and so
// do line breaks at the end.
func pseudo(text string) string {
	body := strings.TrimRight(text, "\n")
	if body == "" {
		return text
	}
	vs, _ := verbs(body)
	var b strings.Builder
	b.WriteByte('[')
	from, letters := 0, 0
	add := func(s string) {
		b.WriteString(accents.Replace(s))
		letters += utf8.RuneCountInString(s)
	}
	for _, v := range vs {
		add(body[from:v.start])
		b.WriteString(body[v.start:v.end])
		from = v.end
	}
	add(body[from:])
	b.WriteString(strings.Repeat("·", (letters*2+4)/5))
	b.WriteByte(']')
	b.WriteString(text[len(body):])
	return b.String()
}
