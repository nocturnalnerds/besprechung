package sfu

import (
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

func negotiateConnection(pc *webrtc.PeerConnection, offer webrtc.SessionDescription) (sesDesc *webrtc.SessionDescription, err error) {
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

	<-gatherComplete

	return pc.LocalDescription(), nil
}

func (s *SFU) forward(pc *webrtc.PeerConnection, room string, remote *webrtc.TrackRemote) {
	local, err := webrtc.NewTrackLocalStaticRTP(
		remote.Codec().RTPCodecCapability,
		remote.ID(),
		remote.StreamID(),
	)
	if err != nil {
		log.Printf("room %s: create local track: %v", room, err)
		_ = pc.Close()
		return
	}

	if err := s.rooms.Set(room, local); err != nil {
		log.Printf("room %s: set track: %v", room, err)
		_ = pc.Close()
		return
	}
	defer s.rooms.Remove(room, local)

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

	for {
		pkt, _, err := remote.ReadRTP()
		if err != nil {
			if !errors.Is(err, io.EOF) {
				log.Printf("room %s: read rtp: %v", room, err)
			}
			return
		}

		if err := local.WriteRTP(pkt); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			log.Printf("room %s: write rtp: %v", room, err)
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

func (s *SFU) Publish(room string, offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {

	if _, busy := s.rooms.Get(room); busy {
		return nil, ErrRoomBusy
	}

	pc, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	pc.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		log.Printf("got %s track: %s", remote.Kind(), remote.Codec().MimeType)
		if remote.Kind() == webrtc.RTPCodecTypeVideo {
			s.forward(pc, room, remote)
		} else {
			drain(remote) // read and discard audio dulu
		}
	})

	return negotiateConnection(pc, offer)
}

func (s *SFU) Subscribe(room string, offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	track, ok := s.rooms.Get(room)
	if !ok {
		return nil, ErrNoPublisher
	}

	pc, err := newPeerConnection()
	if err != nil {
		return nil, err
	}

	rtpSender, err := pc.AddTrack(track)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}

	go func() {
		rtcpBuf := make([]byte, 1500)
		for {
			if _, _, err := rtpSender.Read(rtcpBuf); err != nil {
				return
			}
		}
	}()

	return negotiateConnection(pc, offer)
}
