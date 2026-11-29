package handler

import (
	"besprechung/model"
	"encoding/json"
	"net/http"
)

func RoomHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	roomName := r.PathValue("roomName")
	if len(roomName) > 64 {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(model.ErrorResponse{ErrorMessage: "Bad Request", ErrorCode: 400})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(model.NewSuccessResponse(200, "room found", &model.Room{Name: roomName}))
}
