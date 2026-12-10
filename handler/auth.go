package handler

import (
	"errors"
	"net/http"
	"strings"

	"besprechung/model"
)

// Verifier is the one thing the handlers need from the hub.
type Verifier interface {
	Verify(room, userID, token string) error
}

// authenticate checks ?user= and the Bearer token against the hub.
// On failure write error
func authenticate(w http.ResponseWriter, r *http.Request, v Verifier, roomName string) (user string, ok bool) {
	user = r.URL.Query().Get("user")
	token, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if user == "" || !found || token == "" {
		model.WriteError(w, http.StatusUnauthorized, "missing credentials")
		return "", false
	}

	err := v.Verify(roomName, user, token)
	switch {
	case err == nil:
		return user, true
	case errors.Is(err, model.ErrUnauthorized):
		model.WriteError(w, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, model.ErrClosed):
		model.WriteError(w, http.StatusServiceUnavailable, "server is shutting down")
	default:
		model.WriteError(w, http.StatusInternalServerError, "internal error")
	}
	return "", false
}
