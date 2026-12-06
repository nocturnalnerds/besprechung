package sfu

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// newRooms starts a registry and stops it automatically when the test ends.
func newRooms(t *testing.T) *Rooms {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	r := NewRooms()
	go r.Run(ctx)
	return r
}

func newTrack(t *testing.T) *webrtc.TrackLocalStaticRTP {
	t.Helper()
	tr, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}, "video", "pion")
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestSetGet(t *testing.T) {
	r := newRooms(t)
	track := newTrack(t)

	if err := r.Set("lobby", track); err != nil {
		t.Fatal(err)
	}
	if got, ok := r.Get("lobby"); !ok || got != track {
		t.Fatalf("got %v, %v; want the stored track", got, ok)
	}
	if _, ok := r.Get("other"); ok {
		t.Fatal("an unknown room should have no track")
	}
}

func TestSecondPublisherRejected(t *testing.T) {
	r := newRooms(t)
	first, second := newTrack(t), newTrack(t)

	if err := r.Set("lobby", first); err != nil {
		t.Fatal(err)
	}
	if err := r.Set("lobby", second); !errors.Is(err, ErrRoomBusy) {
		t.Fatalf("got %v, want ErrRoomBusy", err)
	}
	if got, _ := r.Get("lobby"); got != first {
		t.Fatal("the first track should still be stored")
	}
}

func TestRemoveOnlyMatching(t *testing.T) {
	r := newRooms(t)
	track, other := newTrack(t), newTrack(t)
	r.Set("lobby", track)

	r.Remove("lobby", other) // a stale cleanup: must change nothing
	if _, ok := r.Get("lobby"); !ok {
		t.Fatal("removing a different track must not empty the room")
	}

	r.Remove("lobby", track)
	if _, ok := r.Get("lobby"); ok {
		t.Fatal("removing the stored track should empty the room")
	}
	if err := r.Set("lobby", other); err != nil { // the room is free again
		t.Fatal(err)
	}
}

func TestStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := NewRooms()
	go r.Run(ctx)
	cancel()

	select {
	case <-r.done:
	case <-time.After(time.Second):
		t.Fatal("registry did not stop")
	}

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		track := newTrack(t)
		if err := r.Set("lobby", track); !errors.Is(err, ErrClosed) {
			t.Errorf("Set: got %v, want ErrClosed", err)
		}
		if _, ok := r.Get("lobby"); ok {
			t.Error("Get on a stopped registry should return false")
		}
		r.Remove("lobby", track) // must return, not hang
	}()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("calls on a stopped registry should return, not hang")
	}
}
