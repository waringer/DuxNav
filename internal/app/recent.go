package app

import "slices"

// AddRecent returns list with p moved or added to the front (paths
// compared like samePath), at most limit long.
func AddRecent(list []string, p string, limit int) []string {
	out := make([]string, 0, min(len(list)+1, limit))
	out = append(out, p)
	for _, q := range list {
		if len(out) == limit {
			break
		}
		if !samePath(q, p) {
			out = append(out, q)
		}
	}
	return slices.Clip(out)
}
