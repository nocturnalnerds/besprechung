package room

import (
	"besprechung/model"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
)

const want int = 100

func TestConcurrentJoin(t *testing.T) {
	h := NewHub()
	go h.Run()

	var wg sync.WaitGroup
	for range want {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Join("lobby") // the hub now makes each ID
		}()
	}
	wg.Wait()

	if got := h.Count("lobby"); got != want {
		t.Fatalf("got %d users, want %d", got, want)
	}
}

func TestLeave(t *testing.T) {
	h := NewHub()
	go h.Run()

	aliceID, _ := h.Join("lobby")
	h.Join("lobby")
	h.Leave("lobby", aliceID)

	if got := h.Count("lobby"); got != 1 {
		t.Fatalf("got %d users, want %d", got, 1)
	}
}

func TestNotify(t *testing.T) {
	h := NewHub()
	go h.Run()

	_, alice := h.Join("lobby")
	bobID, bob := h.Join("lobby")

	if got := <-alice; got.Type != EventWelcome {
		t.Fatalf("got %+v, want welcome", got)
	}
	<-bob // discard Bob's welcome

	want := model.Event{Type: EventJoined, UserID: bobID}
	if got := <-alice; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	h.Leave("lobby", bobID)

	want = model.Event{Type: EventLeft, UserID: bobID}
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

	aliceID, alice := h.Join("lobby")
	bobID, bob := h.Join("lobby")
	_, carol := h.Join("lobby")
	aliceWelcome := <-alice
	<-bob   // welcome
	<-bob   // carol joined
	<-carol // welcome

	h.Send("lobby", aliceID, aliceWelcome.Token, bobID, json.RawMessage(`"hi"`))

	if got := <-bob; got.Type != EventSignal || got.UserID != aliceID {
		t.Fatalf("got %+v", got)
	}

	h.Count("lobby") // returns only after the hub finished the send
	if len(carol) != 0 {
		t.Fatal("carol should receive nothing")
	}
}

func TestUniqueIDs(t *testing.T) {
	h := NewHub()
	go h.Run()

	id1, _ := h.Join("lobby")
	id2, _ := h.Join("lobby")

	if id1 == id2 {
		t.Fatal("IDs should differ")
	}
	if got := h.Count("lobby"); got != 2 {
		t.Fatalf("got %d users, want 2", got)
	}
}

func TestSendRejectsWrongToken(t *testing.T) {
	h := NewHub()
	go h.Run()

	aliceID, _ := h.Join("lobby")
	bobID, bob := h.Join("lobby")
	<-bob // welcome

	h.Send("lobby", aliceID, "wrong", bobID, json.RawMessage(`"hi"`))

	h.Count("lobby") // returns only after the hub finished the send
	if len(bob) != 0 {
		t.Fatal("bob should receive nothing")
	}
}

func TestSendUnknownPeer(t *testing.T) {
	h := NewHub()
	go h.Run()

	aliceID, alice := h.Join("lobby")
	aliceWelcome := <-alice

	err := h.Send("lobby", aliceID, aliceWelcome.Token, "nobody", json.RawMessage(`"hi"`))
	if !errors.Is(err, model.ErrNoPeer) {
		t.Fatalf("got %v, want ErrNoPeer", err)
	}
}