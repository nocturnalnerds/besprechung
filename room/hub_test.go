package room

import (
	"strconv"
	"sync"
	"testing"
)

const want int = 100

func TestConcurrentJoin(t *testing.T) {
	h := NewHub()
	go h.Run()

	var wg sync.WaitGroup
	for i := range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()                  // tell wg this goroutine finished
			h.Join("lobby", strconv.Itoa(i)) // a unique ID each time
		}()
	}
	wg.Wait()

	if got := h.Count("lobby"); got != want {
		t.Fatalf("got %d users, want 100", got)
	}
}
