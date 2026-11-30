package room

import (
	"besprechung/model"
	"encoding/json"
	"reflect"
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

func TestLeave(t *testing.T) {
	h := NewHub()
	go h.Run()

	h.Join("lobby", "alice")
	h.Join("lobby", "bob")
	h.Leave("lobby", "alice")

	if got := h.Count("lobby"); got != 1 {
		t.Fatalf("got %d users, want %d", got, 1)
	}
}

func TestNotify(t *testing.T) {
	h := NewHub()
	go h.Run()

	alice := h.Join("lobby", "alice")
	bob := h.Join("lobby", "bob")

	if got := <-alice; got.Type != EventWelcome {
		t.Fatalf("got %+v, want welcome", got)
	}
	<-bob // discard Bob's welcome

	want := model.Event{Type: EventJoined, UserID: "bob"}
	if got := <-alice; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	h.Leave("lobby", "bob")

	want = model.Event{Type: EventLeft, UserID: "bob"}
	if got := <-alice; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	if _, open := <-bob; open {
		t.Fatal("bob's channel should be closed")
	}
}

func TestSend(t *testing.T) {
	h := NewHub()
	go h.Run()

	h.Join("lobby", "alice")
	bob := h.Join("lobby", "bob")
	carol := h.Join("lobby", "carol")
	<-bob   // welcome
	<-bob   // carol joined
	<-carol // welcome

	h.Send("lobby", "alice", "bob", json.RawMessage(`"hi"`))

	if got := <-bob; got.Type != EventSignal || got.UserID != "alice" {
		t.Fatalf("got %+v", got)
	}

	h.Count("lobby") // returns only after the hub finished the send
	if len(carol) != 0 {
		t.Fatal("carol should receive nothing")
	}
}
