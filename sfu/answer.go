// Package sfu holds the WebRTC code (Pion). It knows nothing about HTTP.
package sfu

import (
	"log"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// How often we ask the sender for a fresh keyframe (a complete picture).
const keyframeInterval = 3 * time.Second

func Answer(offer webrtc.SessionDescription) (*webrtc.SessionDescription, error) {
	// Based on https://github.com/pion/webrtc/blob/main/examples/reflect/main.go
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}},
	})
	if err != nil {
		return nil, err
	}

	// Close the connection when it fails, so dead calls don't pile up.
	pc.OnConnectionStateChange(func(s webrtc.PeerConnectionState) {
		log.Printf("connection state: %s", s)
		if s == webrtc.PeerConnectionStateFailed {
			pc.Close()
		}
	})

	// The track we send back. It must exist before CreateAnswer.
	outputTrack, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8}, "video", "pion",
	)
	if err != nil {
		pc.Close()
		return nil, err
	}
	rtpSender, err := pc.AddTrack(outputTrack)
	if err != nil {
		pc.Close()
		return nil, err
	}

	// Read (and discard) the feedback the browser sends about our video.
	// Reading is what lets Pion process it.
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := rtpSender.Read(buf); err != nil {
				return
			}
		}
	}()

	// Runs once for each track the browser sends (audio and video).
	pc.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		log.Printf("got %s track: %s", remote.Kind(), remote.Codec().MimeType)
		isVideo := remote.Kind() == webrtc.RTPCodecTypeVideo

		if isVideo {
			done := make(chan struct{})
			defer close(done) // stops the keyframe goroutine when this loop ends
			go requestKeyframes(pc, remote, done)
		}

		for {
			pkt, _, err := remote.ReadRTP() // one packet from the browser
			if err != nil {
				return // the call ended
			}
			if isVideo { // only video is sent back; audio is read and dropped
				if err := outputTrack.WriteRTP(pkt); err != nil {
					return
				}
			}
		}
	})

	if err := pc.SetRemoteDescription(offer); err != nil {
		pc.Close()
		return nil, err
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		pc.Close()
		return nil, err
	}

	gatherComplete := webrtc.GatheringCompletePromise(pc) // before SetLocalDescription
	if err := pc.SetLocalDescription(answer); err != nil {
		pc.Close()
		return nil, err
	}
	<-gatherComplete

	return pc.LocalDescription(), nil
}

func requestKeyframes(pc *webrtc.PeerConnection, remote *webrtc.TrackRemote, done <-chan struct{}) {
	ticker := time.NewTicker(keyframeInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			err := pc.WriteRTCP([]rtcp.Packet{
				&rtcp.PictureLossIndication{MediaSSRC: uint32(remote.SSRC())},
			})
			if err != nil {
				return
			}
		case <-done:
			return
		}
	}
}
