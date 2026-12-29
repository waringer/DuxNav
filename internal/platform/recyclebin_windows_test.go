package platform

import (
	"context"
	"testing"
	"time"
)

// TestWatchRecycleBin: the watcher registers with the shell (the bin is only
// watched, not changed) and ends with its context.
func TestWatchRecycleBin(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- WatchRecycleBin(ctx, func() {}) }()
	time.Sleep(100 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("the watcher ended early: %v", err)
	default:
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the watcher did not end")
	}
	// A second watcher after the first: the class is registered once.
	ctx, cancel = context.WithCancel(context.Background())
	go func() { done <- WatchRecycleBin(ctx, func() {}) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
