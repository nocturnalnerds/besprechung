package sfu

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

const (
	video = webrtc.RTPCodecTypeVideo
	audio = webrtc.RTPCodecTypeAudio
)

// newRooms starts a Rooms actor that is stopped when the test ends.
func newRooms(t *testing.T) *Rooms {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := NewRooms()
	go r.Run(ctx)
	t.Cleanup(cancel)
	return r
}

// newTrack makes a distinct local track of the given kind.
// Every call returns a new pointer, which is what the registry compares.
func newTrack(t *testing.T, kind webrtc.RTPCodecType) *webrtc.TrackLocalStaticRTP {
	t.Helper()
	mime := webrtc.MimeTypeVP8
	if kind == audio {
		mime = webrtc.MimeTypeOpus
	}
	track, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: mime}, "id", "stream",
	)
	if err != nil {
		t.Fatal(err)
	}
	return track
}

// publish sets both tracks for a user and returns them.
func publish(t *testing.T, r *Rooms, room, user string) (v, a *webrtc.TrackLocalStaticRTP) {
	t.Helper()
	v, a = newTrack(t, video), newTrack(t, audio)
	if err := r.Set(room, user, video, v, Sources{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Set(room, user, audio, a, Sources{}); err != nil {
		t.Fatal(err)
	}
	return v, a
}

func TestSetGet(t *testing.T) {
	r := newRooms(t)
	v, a := newTrack(t, video), newTrack(t, audio)

	if err := r.Set("lobby", "alice", video, v, Sources{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.Get("lobby", "alice"); ok {
		t.Fatal("video only: Get must not be ready")
	}

	if err := r.Set("lobby", "alice", audio, a, Sources{}); err != nil {
		t.Fatal(err)
	}
	p, ok := r.Get("lobby", "alice")
	if !ok || p.Video != v || p.Audio != a {
		t.Fatalf("got %+v, ok=%v", p, ok)
	}
}

func TestGetUnknown(t *testing.T) {
	r := newRooms(t)
	if _, ok := r.Get("lobby", "nobody"); ok {
		t.Fatal("unknown user must not be found")
	}
}

func TestUsersIndependent(t *testing.T) {
	r := newRooms(t)
	av, aa := publish(t, r, "lobby", "alice")
	bv, ba := publish(t, r, "lobby", "bob")   // same room, other user
	cv, ca := publish(t, r, "other", "alice") // same user, other room

	for _, c := range []struct {
		room, user string
		v, a       *webrtc.TrackLocalStaticRTP
	}{
		{"lobby", "alice", av, aa},
		{"lobby", "bob", bv, ba},
		{"other", "alice", cv, ca},
	} {
		p, ok := r.Get(c.room, c.user)
		if !ok || p.Video != c.v || p.Audio != c.a {
			t.Errorf("%s/%s: got %+v, ok=%v", c.room, c.user, p, ok)
		}
	}
}

func TestDuplicateRejected(t *testing.T) {
	r := newRooms(t)
	v, _ := publish(t, r, "lobby", "alice")

	err := r.Set("lobby", "alice", video, newTrack(t, video), Sources{})
	if !errors.Is(err, ErrAlreadyPublishing) {
		t.Fatalf("second video: got %v, want ErrAlreadyPublishing", err)
	}
	err = r.Set("lobby", "alice", audio, newTrack(t, audio), Sources{})
	if !errors.Is(err, ErrAlreadyPublishing) {
		t.Fatalf("second audio: got %v, want ErrAlreadyPublishing", err)
	}

	// the rejected Set must not have replaced the original track
	if p, _ := r.Get("lobby", "alice"); p.Video != v {
		t.Fatal("original video track was replaced")
	}
}

func TestBadKind(t *testing.T) {
	r := newRooms(t)
	err := r.Set("lobby", "alice", webrtc.RTPCodecType(0), newTrack(t, video), Sources{})
	if !errors.Is(err, ErrBadKind) {
		t.Fatalf("got %v, want ErrBadKind", err)
	}
}

func TestRemoveOnlyMatching(t *testing.T) {
	r := newRooms(t)
	v, a := publish(t, r, "lobby", "alice")

	// a track that was never stored changes nothing
	r.Remove("lobby", "alice", newTrack(t, video))
	if p, ok := r.Get("lobby", "alice"); !ok || p.Video != v || p.Audio != a {
		t.Fatalf("stranger removed something: %+v, ok=%v", p, ok)
	}

	// removing the real video track makes the user not ready,
	// but the audio slot is still held
	r.Remove("lobby", "alice", v)
	if _, ok := r.Get("lobby", "alice"); ok {
		t.Fatal("after removing video, Get must not be ready")
	}
	err := r.Set("lobby", "alice", audio, newTrack(t, audio), Sources{})
	if !errors.Is(err, ErrAlreadyPublishing) {
		t.Fatalf("audio slot should still be taken: got %v", err)
	}

	// the video slot is free again
	if err := r.Set("lobby", "alice", video, newTrack(t, video), Sources{}); err != nil {
		t.Fatalf("video slot should be free: %v", err)
	}
}

func TestRemoveBothFreesEntry(t *testing.T) {
	r := newRooms(t)
	v, a := publish(t, r, "lobby", "alice")

	r.Remove("lobby", "alice", v)
	r.Remove("lobby", "alice", a)

	// the user can publish again from scratch
	publish(t, r, "lobby", "alice")
	if _, ok := r.Get("lobby", "alice"); !ok {
		t.Fatal("republish should be ready")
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
		t.Fatal("Run did not stop")
	}

	if err := r.Set("lobby", "alice", video, newTrack(t, video), Sources{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("Set: got %v, want ErrClosed", err)
	}
	if _, ok := r.Get("lobby", "alice"); ok {
		t.Fatal("Get on a stopped registry must not be ok")
	}
	r.Remove("lobby", "alice", newTrack(t, video)) // must not hang
}

func TestKeyframeStoredAndCleared(t *testing.T) {
	r := newRooms(t)
	called := 0
	done := make(chan struct{})
	v, a := newTrack(t, video), newTrack(t, audio)
	if err := r.Set("lobby", "alice", video, v, Sources{Keyframe: func() { called++ }, Done: done}); err != nil {
		t.Fatal(err)
	}
	if err := r.Set("lobby", "alice", audio, a, Sources{}); err != nil {
		t.Fatal(err)
	}

	p, ok := r.Get("lobby", "alice")
	if !ok || p.Keyframe == nil {
		t.Fatalf("keyframe func missing: %+v", p)
	}
	if p.Done != (<-chan struct{})(done) {
		t.Fatal("Done channel not stored")
	}
	p.Keyframe()
	if called != 1 {
		t.Fatalf("called = %d, want 1", called)
	}

	// a rejected Set must not replace the stored function
	other := 0
	err := r.Set("lobby", "alice", video, newTrack(t, video), Sources{Keyframe: func() { other++ }})
	if !errors.Is(err, ErrAlreadyPublishing) {
		t.Fatalf("got %v, want ErrAlreadyPublishing", err)
	}
	p, _ = r.Get("lobby", "alice")
	p.Keyframe()
	if called != 2 || other != 0 {
		t.Fatalf("rejected Set replaced the keyframe func (called=%d, other=%d)", called, other)
	}

	// removing the video track clears the function with it
	r.Remove("lobby", "alice", v)
	if err := r.Set("lobby", "alice", video, newTrack(t, video), Sources{}); err != nil {
		t.Fatalf("video slot should be free: %v", err)
	}
	if p, _ := r.Get("lobby", "alice"); p.Keyframe != nil || p.Done != nil {
		t.Fatal("old keyframe func or Done survived Remove")
	}
}
