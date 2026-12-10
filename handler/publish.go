package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"besprechung/model"
	"besprechung/sfu"

	"github.com/pion/webrtc/v4"
)

// decodeOffer reads and checks the browser's offer. On failure it has already
// answered (400 bad input, 413 too large), so the caller just returns.
func decodeOffer(w http.ResponseWriter, r *http.Request) (webrtc.SessionDescription, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10) // limit: 64 KiB

	var offer webrtc.SessionDescription
	if err := json.NewDecoder(r.Body).Decode(&offer); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			model.WriteError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return offer, false
		}
		model.WriteError(w, http.StatusBadRequest, "invalid JSON payload")
		return offer, false
	}

	if offer.Type != webrtc.SDPTypeOffer || offer.SDP == "" {
		model.WriteError(w, http.StatusBadRequest, "invalid SDP offer")
		return offer, false
	}

	return offer, true
}

// PublishHandler lets an authenticated user send their camera and microphone.
func PublishHandler(s *sfu.SFU, v Verifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		if roomName == "" || len(roomName) > 64 {
			model.WriteError(w, http.StatusBadRequest, "invalid room")
			return
		}

		// identity first: the user is whoever holds this token, not whatever the URL says
		user, ok := authenticate(w, r, v, roomName)
		if !ok {
			return
		}

		offer, ok := decodeOffer(w, r)
		if !ok {
			return
		}

		answer, err := s.Publish(r.Context(), roomName, user, offer)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return // the client left mid-negotiation
			}
			log.Printf("publish %s/%s: %v", roomName, user, err)
			model.WriteError(w, http.StatusInternalServerError, "internal error")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(answer); err != nil {
			log.Printf("publish %s/%s encode response: %v", roomName, user, err)
		}
	}
}
