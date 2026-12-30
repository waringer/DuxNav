package i18n

import "strings"

// decimalPoint is what stands before the decimals of a number.
const decimalPoint Msg = "decimal\x04."

// Decimal returns number, written with a point, as the language writes it.
func Decimal(number string) string {
	return strings.Replace(number, ".", decimalMark(), 1)
}

// decimalMark is the decimalPoint of the language, "." for the pseudo one.
func decimalMark() string {
	if c := active.Load(); c == nil || c.pseudo {
		return "."
	}
	return T(decimalPoint)
}

// Decimals returns s, a text with numbers written with a point such as
// "1.5MB..2MB", with the numbers as the language writes them.
func Decimals(s string) string { return replaceMark(s, ".", decimalMark()) }

// ParseDecimals is the opposite of Decimals; numbers written with a point
// stay as they are.
func ParseDecimals(s string) string { return replaceMark(s, decimalMark(), ".") }

// replaceMark replaces from by to where a digit follows, but not the end of
// "..", which stands between numbers.
func replaceMark(s, from, to string) string {
	if from == to {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		rest, ok := strings.CutPrefix(s[i:], from)
		if ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' && (from != "." || !strings.HasSuffix(s[:i], ".")) {
			b.WriteString(to)
			i += len(from)
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}
