package shell

import "strings"

// plainLabel returns the text of a Windows menu item as plain text: a
// single "&" (the access key) goes, "&&" becomes "&". DuxNav's menus have
// no access keys.
func plainLabel(label string) string {
	if !strings.Contains(label, "&") {
		return label
	}
	var b strings.Builder
	for i := 0; i < len(label); i++ {
		c := label[i]
		if c != '&' {
			b.WriteByte(c)
			continue
		}
		if i+1 < len(label) && label[i+1] == '&' {
			b.WriteByte('&')
			i++
		}
	}
	return b.String()
}
