package middleware

import "net/http"

func CORS(allowed string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin") // which header names the calling site?

		if origin != "" && origin != allowed {
			w.WriteHeader(http.StatusForbidden) // which status means "forbidden"?
			return
		}

		if origin == allowed {
			w.Header().Set("Access-Control-Allow-Origin", allowed)
		}

		// "preflight": the browser asks permission before some requests
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r) // pass the request on
	})
}
