package sfu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

const pliInterval = 3 * time.Second

type SFU struct {
	rooms *Rooms
}

func New(rooms *Rooms) *SFU { return &SFU{rooms: rooms} }

// newPeerConnection creates a connection that closes itself when it fails.
// The returned channel is closed once the connection is closed, for any reason.
func newPeerConnection() (*webrtc.PeerConnection, <-chan struct{}, error) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}},
	})
	if err != nil {
		return nil, nil, err
	}

	closed := make(chan struct{})
	var once sync.Once
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateFailed:
			_ = pc.Close() // Close moves the state to Closed, which lands in the case below
		case webrtc.PeerConnectionStateClosed:
			once.Do(func() { close(closed) })
		}
	})

	return pc, closed, nil
}

// negotiateConnection applies the browser's offer and returns our answer once
// ICE gathering is complete (non-trickle). It closes pc if anything fails.
func negotiateConnection(ctx context.Context, pc *webrtc.PeerConnection, offer webrtc.SessionDescription) (sesDesc *webrtc.SessionDescription, err error) {
	defer func() {
		if err != nil {
			_ = pc.Close()
		}
	}()

	if err = pc.SetRemoteDescription(offer); err != nil {
		return nil, err
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return nil, err
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc)

	if err = pc.SetLocalDescription(answer); err != nil {
		return nil, fmt.Errorf("set local description: %w", err)
	}

	select {
	case <-gatherComplete:
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	if pc.ConnectionState() == webrtc.PeerConnectionStateClosed {
		return nil, errors.New("peer connection closed during ICE gathering")
	}

	return pc.LocalDescription(), nil
}

func (s *SFU) forward(pc *webrtc.PeerConnection, closed <-chan struct{}, room, user string, remote *webrtc.TrackRemote) {
	local, err := webrtc.NewTrackLocalStaticRTP(
		remote.Codec().RTPCodecCapability,
		remote.ID(),
		remote.StreamID(),
	)
	if err != nil {
		log.Printf("room %s user %s: create local track: %v", room, user, err)
		_ = pc.Close()
		return
	}

	// Only video has keyframes. For audio, plis and request stay nil.
	var plis chan struct{}
	var request func()
	if remote.Kind() == webrtc.RTPCodecTypeVideo {
		plis = make(chan struct{}, 1) // buffer 1: many viewers asking at once become one request
		request = func() {
			select {
			case plis <- struct{}{}:
			default: // a request is already pending
			}
		}
	}

	src := Sources{Keyframe: request, Done: closed}
	if err := s.rooms.Set(room, user, remote.Kind(), local, src); err != nil {
		log.Printf("room %s user %s: set %s track: %v", room, user, remote.Kind(), err)
		_ = pc.Close()
		return
	}
	defer s.rooms.Remove(room, user, local)

	if remote.Kind() == webrtc.RTPCodecTypeVideo {
		done := make(chan struct{})
		defer close(done)

		go func() {
			ticker := time.NewTicker(pliInterval) // safety net if a viewer's request gets lost
			defer ticker.Stop()

			for {
				select {
				case <-done:
					return
				case <-ticker.C:
				case <-plis:
				}
				err := pc.WriteRTCP([]rtcp.Packet{
					&rtcp.PictureLossIndication{MediaSSRC: uint32(remote.SSRC())},
				})
				if err != nil {
					return
				}
			}
		}()
	}

	for {
		pkt, _, err := remote.ReadRTP()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("room %s user %s: read %s rtp: %v", room, user, remote.Kind(), err)
			}
			return
		}

		if err := local.WriteRTP(pkt); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			log.Printf("room %s user %s: write %s rtp: %v", room, user, remote.Kind(), err)
			return
		}
	}
}

func drain(remote *webrtc.TrackRemote) {
	for {
		if _, _, err := remote.ReadRTP(); err != nil {
			return
		}
	}
}

func drainRTCP(sender *webrtc.RTPSender) {
	buf := make([]byte, 1500)
	for {
		if _, _, err := sender.Read(buf); err != nil {
			return
		}
	}
}

// relayFeedback reads what a viewer's browser sends back and passes keyframe
func relayFeedback(sender *webrtc.RTPSender, requestKeyframe func()) {
	for {
		pkts, _, err := sender.ReadRTCP()
		if err != nil {
			return
		}
		for _, p := range pkts {
			switch p.(type) {
			case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
				if requestKeyframe != nil {
					requestKeyframe()
				}
			}
		}
	}
}

func (s *SFU) Publish(ctx context.Context, room, user string, offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	pc, closed, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	pc.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		log.Printf("room %s user %s: got %s track (%s)", room, user, remote.Kind(), remote.Codec().MimeType)
		switch remote.Kind() {
		case webrtc.RTPCodecTypeVideo, webrtc.RTPCodecTypeAudio:
			s.forward(pc, closed, room, user, remote)
		default:
			drain(remote)
		}
	})

	return negotiateConnection(ctx, pc, offer)
}

// Subscribe lets a browser watch the user `target` in `room`.
func (s *SFU) Subscribe(ctx context.Context, room, target string, offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	pub, ok := s.rooms.Get(room, target)
	if !ok {
		return nil, ErrNoPublisher
	}

	pc, closed, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	videoSender, err := pc.AddTrack(pub.Video)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	go relayFeedback(videoSender, pub.Keyframe)

	audioSender, err := pc.AddTrack(pub.Audio)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	go drainRTCP(audioSender)

	answer, err := negotiateConnection(ctx, pc, offer)
	if err != nil {
		return nil, err // negotiateConnection already closed pc
	}

	go func() {
		select {
		case <-pub.Done: // the publisher is gone: stop serving a dead stream
			log.Printf("room %s: closing viewer of %s, publisher gone", room, target)
			_ = pc.Close()
		case <-closed: // this viewer left first: nothing to do
		}
	}()

	return answer, nil
}
