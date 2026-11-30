package handler

import (
	"besprechung/model"
	"besprechung/room"
	"encoding/json"
	"fmt"
	"net/http"
)

func EventsHandler(hub *room.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		userID := r.URL.Query().Get("user")

		if len(roomName) > 64 || userID == "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(model.ErrorResponse{ErrorMessage: "Bad Request", ErrorCode: 400})
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		rc := http.NewResponseController(w)

		events := hub.Join(roomName, userID)
		defer hub.Leave(roomName, userID)
		if err := rc.Flush(); err != nil { // send headers now
			return
		}

		for {
			select {
			case e, ok := <-events:
				if !ok {
					return
				}
				data, err := json.Marshal(e)
				if err != nil {
					return
				}
				fmt.Fprintf(w, "data: %s\n\n", data) // SSE format
				if err := rc.Flush(); err != nil {   // send it immediately
					return
				}
			case <-r.Context().Done(): // client disconnected: check r.Context()
				return
			}
		}
	}
}
