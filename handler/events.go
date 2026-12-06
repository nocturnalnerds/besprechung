package handler

import (
	"besprechung/model"
	"besprechung/room"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

func EventsHandler(hub *room.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")

		if len(roomName) > 64 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(model.ErrorResponse{ErrorMessage: "Bad Request", ErrorCode: 400})
			return
		}
		userId, events, err := hub.Join(roomName)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, model.ErrRoomFull) {
				status = http.StatusConflict // 409
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			json.NewEncoder(w).Encode(model.ErrorResponse{ErrorMessage: http.StatusText(status), ErrorCode: status})
			return
		}
		defer hub.Leave(roomName, userId)

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		rc := http.NewResponseController(w)

		defer hub.Leave(roomName, userId)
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
			case <-r.Context().Done(): // client disconnected -> check r.Context()
				return
			}
		}
	}
}
