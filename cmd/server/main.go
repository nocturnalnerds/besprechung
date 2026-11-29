package main

import (
	"besprechung/handler"
	"fmt"
	"net/http"
)

func main() {

	http.HandleFunc("GET /health", handler.HandleHealth)
	http.HandleFunc("GET /rooms/{roomName}", handler.RoomHandler)
	fmt.Println("Server running at 127.0.0.1:8080")
	err := http.ListenAndServe("127.0.0.1:8080", nil)
	if err != nil {
		fmt.Println("failed to listen", err)
	}

}
