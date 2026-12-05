package main

import (
	"besprechung/handler"
	"besprechung/middleware"
	"besprechung/room"
	"context"
	"fmt"
	"net/http"
)

var ctx = context.Background()

func main() {
	hub := room.NewHub()
	go hub.Run(ctx)

	http.HandleFunc("GET /rooms/{roomName}/events", handler.EventsHandler(hub))
	http.HandleFunc("GET /health", handler.HandleHealth)
	http.HandleFunc("GET /rooms/{roomName}", handler.RoomHandler)
	http.HandleFunc("POST /rooms/{roomName}/signal", handler.SignalHandler(hub))
	fmt.Println("Server running at 127.0.0.1:8080")
	err := http.ListenAndServe("127.0.0.1:8080", middleware.CORS("http://localhost:3000", http.DefaultServeMux))
	if err != nil {
		fmt.Println("failed to listen", err)
	}

}
