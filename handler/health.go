package handler

import (
	"besprechung/model"
	"encoding/json"
	"net/http"
)

func HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(model.NewSuccessResponse(200, "active", &model.HealthResponse{Status: "alive", Code: "200"}))
}
