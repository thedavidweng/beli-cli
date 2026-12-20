// Package app holds use-case orchestration extracted from the CLI layer:
// concurrent fan-out helpers and per-command aggregation logic. Functions
// here depend only on the beli client, never on cobra or output formatting.
package app

import "sync"

// RunFanout runs each task in its own goroutine and waits for all of them.
func RunFanout(tasks ...func()) {
	var wg sync.WaitGroup
	wg.Add(len(tasks))
	for _, task := range tasks {
		go func() {
			defer wg.Done()
			task()
		}()
	}
	wg.Wait()
}
