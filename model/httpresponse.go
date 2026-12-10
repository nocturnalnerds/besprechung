package model

import (
	"encoding/json"
	"errors"
	"net/http"
)

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrNoPeer       = errors.New("peer not found")
	ErrRoomFull     = errors.New("room is full")
	ErrClosed       = errors.New("connection closed")
)

type ErrorResponse struct {
	ErrorMessage string `json:"message"`
	ErrorCode    int    `json:"status"`
}

type SuccessResponse[T any] struct {
	Status  int    `json:"status"`
	Message string `json:"message"`
	Data    *T     `json:"data"`
}

func NewSuccessResponse[T any](status int, message string, data *T) SuccessResponse[T] {
	return SuccessResponse[T]{
		Status:  status,
		Message: message,
		Data:    data,
	}
}

func WriteError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorResponse{ErrorMessage: msg, ErrorCode: status})
}
