package handler

import (
	"besprechung/sfu"
	"encoding/json"
	"fmt"
	"log"
	"net/http"

	"github.com/pion/webrtc/v4"
)

func OfferHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10) // limit: 64 KiB

		w.Header().Set("Content-Type", "application/json")
		var req webrtc.SessionDescription
		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil || req.Type != webrtc.SDPTypeOffer || req.SDP == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		sessionDescriptor, err := sfu.Answer(req)
		if err != nil {
			log.Printf("offer failed: %v", err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		res, err := json.Marshal(sessionDescriptor)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		fmt.Fprintf(w, "%s\n", res)
	}
}
