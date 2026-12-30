package fast

import (
	"runtime"
	"sync"
)

// workers runs the cases of a test on every processor. A case must report with t.Error, never t.Fatal, and the test must wait before it returns or reads what the cases write.
type workers struct {
	wg sync.WaitGroup
	// slots bounds how many cases are under way, and so how many of their inputs are held at once.
	slots chan struct{}
	// mu is for what the cases write.
	mu sync.Mutex
}

func newWorkers() *workers {
	return &workers{
		slots: make(chan struct{}, runtime.GOMAXPROCS(0)),
	}
}

func (w *workers) do(f func()) {
	w.slots <- struct{}{}

	w.wg.Go(func() {
		defer func() {
			<-w.slots
		}()

		f()
	})
}

func (w *workers) wait() {
	w.wg.Wait()
}
