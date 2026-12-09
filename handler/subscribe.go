package handler

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"besprechung/sfu"
)

func SubscribeHandler(s *sfu.SFU) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		if len(roomName) > 64 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		offer, ok := decodeOffer(w, r) // should be 400
		if !ok {
			return
		}

		answer, err := s.Subscribe(roomName, offer)
		switch {
		case errors.Is(err, sfu.ErrNoPublisher):
			w.WriteHeader(http.StatusNotFound) // 404
			return
		case err != nil:
			log.Printf("subscribe %s: %v", roomName, err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(answer)
	}
}
