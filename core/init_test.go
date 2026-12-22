package core

import (
	"runtime"
	"sync"
	"testing"
)

func TestConcurrentInitHasOneWinner(t *testing.T) {
	previous := runtime.GOMAXPROCS(8)
	defer runtime.GOMAXPROCS(previous)
	for round := 0; round < 50; round++ {
		t.Run("race", testConcurrentInit)
	}
}

func testConcurrentInit(t *testing.T) {
	dir := t.TempDir()
	const writers = 32
	start := make(chan struct{})
	results := make(chan error, writers)
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); <-start; _, err := Init(dir, "alice"); results <- err }()
	}
	close(start)
	wg.Wait()
	close(results)
	winners := 0
	for err := range results {
		if err == nil {
			winners++
		} else if AsError(err).Kind != KindConflict {
			t.Errorf("init: %v", err)
		}
	}
	if winners != 1 {
		t.Fatalf("%d initializers succeeded; want exactly one", winners)
	}
}
