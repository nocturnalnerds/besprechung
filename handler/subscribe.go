package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"besprechung/model"
	"besprechung/sfu"
)

// SubscribeHandler lets an authenticated user watch another user (?target=).
func SubscribeHandler(s *sfu.SFU, v Verifier) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		if roomName == "" || len(roomName) > 64 {
			model.WriteError(w, http.StatusBadRequest, "invalid room")
			return
		}

		// the viewer must be a verified member of this room too
		if _, ok := authenticate(w, r, v, roomName); !ok {
			return
		}

		target := r.URL.Query().Get("target")
		if target == "" {
			model.WriteError(w, http.StatusBadRequest, "missing target")
			return
		}

		offer, ok := decodeOffer(w, r)
		if !ok {
			return
		}

		answer, err := s.Subscribe(r.Context(), roomName, target, offer)
		switch {
		case errors.Is(err, sfu.ErrNoPublisher):
			model.WriteError(w, http.StatusNotFound, "target is not publishing")
			return
		case errors.Is(err, context.Canceled):
			return // the client left mid-negotiation
		case err != nil:
			log.Printf("subscribe %s -> %s: %v", roomName, target, err)
			model.WriteError(w, http.StatusInternalServerError, "internal error")
			return
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(answer); err != nil {
			log.Printf("subscribe %s -> %s encode response: %v", roomName, target, err)
		}
	}
}
