package sfu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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
func newPeerConnection() (*webrtc.PeerConnection, error) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}},
	})
	if err != nil {
		return nil, err
	}
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed {
			_ = pc.Close()
		}
	})

	return pc, nil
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

func (s *SFU) forward(pc *webrtc.PeerConnection, room, user string, remote *webrtc.TrackRemote) {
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

	if err := s.rooms.Set(room, user, remote.Kind(), local); err != nil {
		log.Printf("room %s user %s: set %s track: %v", room, user, remote.Kind(), err)
		_ = pc.Close()
		return
	}
	defer s.rooms.Remove(room, user, local)

	// Keyframes only exist for video, so only video needs the PLI ticker.
	if remote.Kind() == webrtc.RTPCodecTypeVideo {
		done := make(chan struct{})
		defer close(done)

		go func() {
			ticker := time.NewTicker(pliInterval)
			defer ticker.Stop()

			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					err := pc.WriteRTCP([]rtcp.Packet{
						&rtcp.PictureLossIndication{MediaSSRC: uint32(remote.SSRC())},
					})
					if err != nil {
						return
					}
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

func (s *SFU) Publish(ctx context.Context, room, user string, offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	pc, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	pc.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		log.Printf("room %s user %s: got %s track (%s)", room, user, remote.Kind(), remote.Codec().MimeType)
		switch remote.Kind() {
		case webrtc.RTPCodecTypeVideo, webrtc.RTPCodecTypeAudio:
			s.forward(pc, room, user, remote)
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

	pc, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	added := 0
	for _, track := range []*webrtc.TrackLocalStaticRTP{pub.Video, pub.Audio} {
		if track == nil {
			continue
		}
		sender, err := pc.AddTrack(track)
		if err != nil {
			_ = pc.Close()
			return nil, err
		}
		go drainRTCP(sender)
		added++
	}
	if added == 0 {
		_ = pc.Close()
		return nil, ErrNoPublisher
	}

	return negotiateConnection(ctx, pc, offer)
}
