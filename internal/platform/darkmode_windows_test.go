package platform

import (
	"context"
	"testing"
	"time"
)

// TestSystemDarkMode: Windows 10 and later say whether apps should be dark
// (only read here); the watcher ends with its context.
func TestSystemDarkMode(t *testing.T) {
	if _, ok := SystemDarkMode(); !ok {
		t.Error("no light/dark choice in the registry")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- WatchSystemDarkMode(ctx, func() {}) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the watcher did not end")
	}
}
