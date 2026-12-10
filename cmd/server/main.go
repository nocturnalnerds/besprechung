package main

import (
	"besprechung/handler"
	"besprechung/middleware"
	"besprechung/room"
	"besprechung/sfu"
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// Trap os.Interrupt and SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hub := room.NewHub()
	go hub.Run(ctx)

	rooms := sfu.NewRooms()
	go rooms.Run(ctx)
	s := sfu.New(rooms)

	http.HandleFunc("GET /rooms/{roomName}/events", handler.EventsHandler(hub))
	http.HandleFunc("GET /health", handler.HandleHealth)
	http.HandleFunc("GET /rooms/{roomName}", handler.RoomHandler)
	http.HandleFunc("POST /rooms/{roomName}/signal", handler.SignalHandler(hub))
	http.HandleFunc("POST /rooms/{roomName}/offer", handler.OfferHandler())
	http.HandleFunc("POST /rooms/{roomName}/publish", handler.PublishHandler(s, hub))
	http.HandleFunc("POST /rooms/{roomName}/subscribe", handler.SubscribeHandler(s, hub))

	srv := &http.Server{
		Addr:              "127.0.0.1:8080",
		Handler:           middleware.CORS("http://localhost:3000", http.DefaultServeMux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	fmt.Println("Server running at", srv.Addr)

	select {
	case err := <-errCh:
		fmt.Println("failed to listen:", err)
		return
	// trap Ctrl + C, SIGTERM / SIGINT???
	case <-ctx.Done():
		fmt.Println("shutting down...")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fmt.Println("shutdown:", err)
	}

}
