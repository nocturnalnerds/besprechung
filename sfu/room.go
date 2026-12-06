package sfu

import (
	"context"
	"errors"

	"github.com/pion/webrtc/v4"
)

var (
	ErrRoomBusy    = errors.New("room already has a publisher")
	ErrClosed      = errors.New("rooms registry is shut down")
	ErrNoPublisher = errors.New("no publisher exist")
)

type setRequest struct {
	room  string
	track *webrtc.TrackLocalStaticRTP
	reply chan error
}

type getReply struct {
	track *webrtc.TrackLocalStaticRTP
	ok    bool
}

type getRequest struct {
	room  string
	reply chan getReply
}

type removeRequest struct {
	room  string
	track *webrtc.TrackLocalStaticRTP
}

type Rooms struct {
	set    chan setRequest
	get    chan getRequest
	remove chan removeRequest
	done   chan struct{}
}

func NewRooms() *Rooms {
	return &Rooms{
		set:    make(chan setRequest),
		get:    make(chan getRequest),
		remove: make(chan removeRequest),
		done:   make(chan struct{}),
	}
}

func (r *Rooms) Run(ctx context.Context) {
	defer close(r.done)
	tracks := make(map[string]*webrtc.TrackLocalStaticRTP)

	for {
		select {
		case req := <-r.set:
			if _, exists := tracks[req.room]; exists {
				req.reply <- ErrRoomBusy
				continue
			}
			tracks[req.room] = req.track
			req.reply <- nil // success

		case req := <-r.get:
			t, ok := tracks[req.room]
			req.reply <- getReply{track: t, ok: ok}

		case req := <-r.remove:
			if tracks[req.room] == req.track {
				delete(tracks, req.room)
			}

		case <-ctx.Done():
			return
		}
	}
}

func (r *Rooms) Set(room string, track *webrtc.TrackLocalStaticRTP) error {
	reply := make(chan error, 1)
	select {
	case r.set <- setRequest{room: room, track: track, reply: reply}:
	case <-r.done:
		return ErrClosed
	}
	return <-reply
}

func (r *Rooms) Get(room string) (*webrtc.TrackLocalStaticRTP, bool) {
	reply := make(chan getReply, 1)
	select {
	case r.get <- getRequest{room: room, reply: reply}:
	case <-r.done:
		return nil, false
	}
	g := <-reply
	return g.track, g.ok
}

func (r *Rooms) Remove(room string, track *webrtc.TrackLocalStaticRTP) {
	select {
	case r.remove <- removeRequest{room: room, track: track}:
	case <-r.done:
	}
}
