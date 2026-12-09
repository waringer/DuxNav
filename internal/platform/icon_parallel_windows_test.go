//go:build windows

package platform

import (
	"sync"
	"testing"
)

// Threads that start loading icons at the same time all get them.
func TestIconParallel(t *testing.T) {
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, err := IconThread()
			if err != nil {
				t.Errorf("w%d: %v", w, err)
				return
			}
			defer done()
			for _, p := range []string{"x.txt", "x.pdf", "x"} {
				if _, err := IconIndex(p, p == "x", false); err != nil {
					t.Errorf("w%d %s: %v", w, p, err)
				}
			}
		}()
	}
	wg.Wait()
}
