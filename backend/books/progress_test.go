package books

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"flatnasgo-backend/config"
)

// Regression: concurrent progress saves (reader mount + scroll save racing)
// used one shared tmp path, so a rename could move the file out from under
// another writer and surface as a 500.
func TestSaveProgressConcurrent(t *testing.T) {
	orig := config.DataDir
	config.DataDir = t.TempDir()
	progMu.Lock()
	prog = nil
	progLoaded = false
	progMu.Unlock()
	defer func() {
		config.DataDir = orig
		progMu.Lock()
		prog = nil
		progLoaded = false
		progMu.Unlock()
	}()

	const n = 32
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- SaveProgress(Progress{
				BookID:  fmt.Sprintf("book-%02d", i),
				Chapter: 1,
				Percent: 50,
				Offset:  0.5,
				Locator: "chapter:1@0.5",
			})
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent SaveProgress: %v", err)
		}
	}
	if got := len(AllProgress()); got != n {
		t.Errorf("AllProgress() = %d entries, want %d", got, n)
	}

	if err := SaveProgress(Progress{BookID: "clamp", Percent: 150, Offset: 2}); err != nil {
		t.Fatalf("SaveProgress clamp: %v", err)
	}
	p, ok := ProgressOf("clamp")
	if !ok || p.Percent != 100 || p.Offset != 1 {
		t.Errorf("clamped progress = %+v (ok=%v), want percent=100 offset=1", p, ok)
	}
	if strings.Contains(p.Locator, "NaN") {
		t.Errorf("locator = %q, want no NaN", p.Locator)
	}
}
