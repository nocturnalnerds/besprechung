package handler

import (
	"besprechung/model"
	"besprechung/room"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func SignalHandler(hub *room.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomName := r.PathValue("roomName")
		from := r.URL.Query().Get("user")
		w.Header().Set("Content-Type", "application/json")
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10) // limit: 64 KiB

		var req model.Signal
		err := json.NewDecoder(r.Body).Decode(&req)

		if err != nil || from == "" || req.To == "" || len(req.Data) == 0 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			w.WriteHeader(http.StatusUnauthorized) // 401
			return
		}

		err = hub.Send(roomName, from, token, req.To, req.Data)
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, model.ErrUnauthorized):
			w.WriteHeader(http.StatusUnauthorized)
		case errors.Is(err, model.ErrNoPeer):
			w.WriteHeader(http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusInternalServerError)
		}
	}
}
