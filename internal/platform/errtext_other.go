//go:build !windows

package platform

// ErrorText returns what the system says about the error code in the
// language tag. Other systems than Windows have no such texts: "".
func ErrorText(code uint32, tag string) string { return "" }
