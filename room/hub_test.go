package room

import (
	"besprechung/model"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

// newHub starts a hub and stops it automatically when the test ends.
func newHub(t *testing.T) *Hub {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h := NewHub()
	go h.Run(ctx)
	return h
}

// join is a test helper: it fails the test if the join is rejected.
func join(t *testing.T, h *Hub, room string) (string, <-chan model.Event) {
	t.Helper()
	id, ch, err := h.Join(room)
	if err != nil {
		t.Fatal(err)
	}
	return id, ch
}

func TestConcurrentJoin(t *testing.T) {
	h := newHub(t)

	var wg sync.WaitGroup
	for range maxPeers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// t.Fatal must not be called from another goroutine, so use t.Error.
			if _, _, err := h.Join("lobby"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()

	if got := h.Count("lobby"); got != maxPeers {
		t.Fatalf("got %d users, want %d", got, maxPeers)
	}
}

func TestLeave(t *testing.T) {
	h := newHub(t)

	aliceID, _ := join(t, h, "lobby")
	join(t, h, "lobby")
	h.Leave("lobby", aliceID)

	if got := h.Count("lobby"); got != 1 {
		t.Fatalf("got %d users, want %d", got, 1)
	}
}

func TestNotify(t *testing.T) {
	h := newHub(t)

	_, alice := join(t, h, "lobby")
	bobID, bob := join(t, h, "lobby")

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
	h := newHub(t)

	aliceID, alice := join(t, h, "lobby")
	bobID, bob := join(t, h, "lobby")
	_, carol := join(t, h, "lobby")
	aliceWelcome := <-alice
	<-bob   // welcome
	<-bob   // carol joined
	<-carol // welcome

	if err := h.Send("lobby", aliceID, aliceWelcome.Token, bobID, json.RawMessage(`"hi"`)); err != nil {
		t.Fatal(err)
	}

	if got := <-bob; got.Type != EventSignal || got.UserID != aliceID {
		t.Fatalf("got %+v", got)
	}

	h.Count("lobby") // returns only after the hub finished the send
	if len(carol) != 0 {
		t.Fatal("carol should receive nothing")
	}
}

func TestUniqueIDs(t *testing.T) {
	h := newHub(t)

	id1, _ := join(t, h, "lobby")
	id2, _ := join(t, h, "lobby")

	if id1 == id2 {
		t.Fatal("IDs should differ")
	}
	if got := h.Count("lobby"); got != 2 {
		t.Fatalf("got %d users, want 2", got)
	}
}

func TestSendRejectsWrongToken(t *testing.T) {
	h := newHub(t)

	aliceID, _ := join(t, h, "lobby")
	bobID, bob := join(t, h, "lobby")
	<-bob // welcome

	err := h.Send("lobby", aliceID, "wrong", bobID, json.RawMessage(`"hi"`))
	if !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("got %v, want ErrUnauthorized", err)
	}
	if len(bob) != 0 {
		t.Fatal("bob should receive nothing")
	}
}

func TestSendUnknownPeer(t *testing.T) {
	h := newHub(t)

	aliceID, alice := join(t, h, "lobby")
	aliceWelcome := <-alice

	err := h.Send("lobby", aliceID, aliceWelcome.Token, "nobody", json.RawMessage(`"hi"`))
	if !errors.Is(err, model.ErrNoPeer) {
		t.Fatalf("got %v, want ErrNoPeer", err)
	}
}

func TestRoomFull(t *testing.T) {
	h := newHub(t)

	for range maxPeers {
		join(t, h, "lobby")
	}

	if _, _, err := h.Join("lobby"); !errors.Is(err, model.ErrRoomFull) {
		t.Fatalf("got %v, want ErrRoomFull", err)
	}
	if got := h.Count("lobby"); got != maxPeers {
		t.Fatalf("got %d users, want %d", got, maxPeers)
	}
	if _, _, err := h.Join("other"); err != nil {
		t.Fatalf("a different room should still accept users: %v", err)
	}
}

func TestShutdown(t *testing.T) {
	// This test needs its own cancel function, so it doesn't use newHub.
	ctx, cancel := context.WithCancel(context.Background())
	h := NewHub()
	go h.Run(ctx)

	userID, events := join(t, h, "lobby")
	<-events // welcome

	cancel()

	// 1. Every user's channel is closed, so handlers can return.
	select {
	case _, open := <-events:
		if open {
			t.Fatal("expected the channel to be closed")
		}
	case <-time.After(time.Second):
		t.Fatal("channel was not closed after shutdown")
	}

	// 2. The hub reports that it has stopped.
	select {
	case <-h.done:
	case <-time.After(time.Second):
		t.Fatal("hub did not stop")
	}

	// 3. Calls on a stopped hub fail fast instead of hanging.
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if _, _, err := h.Join("lobby"); !errors.Is(err, model.ErrClosed) {
			t.Errorf("Join: got %v, want ErrClosed", err)
		}
		if err := h.Send("lobby", userID, "token", "x", json.RawMessage(`"hi"`)); !errors.Is(err, model.ErrClosed) {
			t.Errorf("Send: got %v, want ErrClosed", err)
		}
		if got := h.Count("lobby"); got != 0 {
			t.Errorf("Count: got %d, want 0", got)
		}
		h.Leave("lobby", userID) // must return, not hang
	}()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("calls on a stopped hub should return, not hang")
	}
}

func TestVerify(t *testing.T) {
	h := newHub(t)
	aliceID, alice := join(t, h, "lobby")
	token := (<-alice).Token // the token is in Alice's welcome event

	if err := h.Verify("lobby", aliceID, token); err != nil {
		t.Fatalf("right token: got %v", err)
	}
	if err := h.Verify("lobby", aliceID, "wrong"); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("wrong token: got %v", err)
	}
	if err := h.Verify("lobby", "nobody", token); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("unknown user: got %v", err)
	}
	if err := h.Verify("other-room", aliceID, token); !errors.Is(err, model.ErrUnauthorized) {
		t.Fatalf("wrong room: got %v", err)
	}
}
