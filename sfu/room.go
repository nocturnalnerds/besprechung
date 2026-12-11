package sfu

import (
	"context"
	"errors"

	"github.com/pion/webrtc/v4"
)

var (
	// ErrRoomBusy    = errors.New("room already has a publisher")
	ErrClosed            = errors.New("rooms registry is shut down")
	ErrNoPublisher       = errors.New("no publisher exist")
	ErrBadKind           = errors.New("bad kind")
	ErrAlreadyPublishing = errors.New("already published")
)

type key struct{ room, user string }

type Sources struct {
	Keyframe func()
	Done     <-chan struct{}
}

type Published struct {
	Video, Audio *webrtc.TrackLocalStaticRTP
	Keyframe     func()
	Done         <-chan struct{}
}

type setRequest struct {
	k     key
	kind  webrtc.RTPCodecType
	track *webrtc.TrackLocalStaticRTP
	src   Sources
	reply chan error
}

type getReply struct {
	pub Published
	ok  bool
}

type getRequest struct {
	k     key
	reply chan getReply
}

type removeRequest struct {
	k     key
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
	published := make(map[key]Published)

	for {
		select {
		case req := <-r.set:
			p := published[req.k] // a COPY: map values aren't addressable
			var slot **webrtc.TrackLocalStaticRTP
			switch req.kind {
			case webrtc.RTPCodecTypeVideo:
				slot = &p.Video
			case webrtc.RTPCodecTypeAudio:
				slot = &p.Audio
			default:
				req.reply <- ErrBadKind
				continue
			}
			if *slot != nil {
				req.reply <- ErrAlreadyPublishing
				continue
			}
			*slot = req.track
			if req.kind == webrtc.RTPCodecTypeVideo {
				p.Keyframe = req.src.Keyframe
				p.Done = req.src.Done
			}
			published[req.k] = p // write the modified copy back
			req.reply <- nil

		case req := <-r.get:
			p, found := published[req.k]
			req.reply <- getReply{p, found && p.Video != nil && p.Audio != nil}

		case req := <-r.remove:
			p := published[req.k]
			if p.Video == req.track {
				// reset keyframe, jangan lupa jancok
				p.Keyframe = nil
				p.Video = nil
			} else if p.Audio == req.track {
				p.Audio = nil
			}
			if p.Video == nil && p.Audio == nil {
				delete(published, req.k)
			} else {
				published[req.k] = p
			}

		case <-ctx.Done():
			return
		}
	}
}

func (r *Rooms) Set(room, user string, kind webrtc.RTPCodecType, track *webrtc.TrackLocalStaticRTP, src Sources) error {
	reply := make(chan error, 1)
	select {
	case r.set <- setRequest{k: key{room, user}, kind: kind, track: track, reply: reply, src: src}:
	case <-r.done:
		return ErrClosed
	}
	return <-reply
}

func (r *Rooms) Get(room, user string) (Published, bool) {
	reply := make(chan getReply, 1)
	select {
	case r.get <- getRequest{k: key{room, user}, reply: reply}:
	case <-r.done:
		return Published{}, false
	}
	g := <-reply
	return g.pub, g.ok
}

func (r *Rooms) Remove(room, user string, track *webrtc.TrackLocalStaticRTP) {
	select {
	case r.remove <- removeRequest{k: key{room, user}, track: track}:
	case <-r.done:
	}
}
