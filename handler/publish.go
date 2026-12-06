package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"besprechung/sfu"

	"github.com/pion/webrtc/v4"
)

// decode, return 404 on fail
func decodeOffer(w http.ResponseWriter, r *http.Request) (webrtc.SessionDescription, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10) // limit: 64 KiB

	var offer webrtc.SessionDescription
	err := json.NewDecoder(r.Body).Decode(&offer)
	if err != nil || offer.Type != webrtc.SDPTypeOffer || offer.SDP == "" {
		w.WriteHeader(http.StatusBadRequest)
		return offer, false
	}
	return offer, true
}

func PublishHandler(s *sfu.SFU) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		if len(roomName) > 64 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		offer, ok := decodeOffer(w, r)
		if !ok {
			return
		}

		answer, err := s.Publish(roomName, offer)
		switch {
		case errors.Is(err, sfu.ErrRoomBusy):
			w.WriteHeader(http.StatusConflict) // should be room full
			return
		case err != nil:
			log.Printf("publish %s: %v", roomName, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(answer)
	}
}
