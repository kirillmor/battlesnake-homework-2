package main

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

const version = "0.7.0"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	server := &http.Server{
		Addr:              net.JoinHostPort("0.0.0.0", port),
		Handler:           newHandler(),
		ReadHeaderTimeout: 2 * time.Second,
		ReadTimeout:       2 * time.Second,
		WriteTimeout:      2 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("Battlesnake %s listening on %s", version, server.Addr)
	log.Fatal(server.ListenAndServe())
}

func newHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]string{
			"apiversion": "1",
			"color":      "#326E66",
			"head":       "default",
			"tail":       "default",
			"version":    version,
		})
	})
	mux.HandleFunc("POST /start", acknowledgeGame)
	mux.HandleFunc("POST /end", acknowledgeGame)
	mux.HandleFunc("POST /move", moveHandler)
	return mux
}

func acknowledgeGame(w http.ResponseWriter, r *http.Request) {
	r.Body.Close()
	w.WriteHeader(http.StatusOK)
}

func moveHandler(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	var request moveRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := decoder.Decode(&request); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid move request", http.StatusBadRequest)
		return
	}
	if decoder.Decode(new(json.RawMessage)) != io.EOF || !request.valid() {
		http.Error(w, "invalid move request", http.StatusBadRequest)
		return
	}
	writeJSON(w, moveResponse{Move: chooseMove(request)})
	if elapsed := time.Since(started); elapsed >= 100*time.Millisecond {
		log.Printf("slow move on turn %d: %s", request.Turn, elapsed)
	}
}

func writeJSON(w http.ResponseWriter, response any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("write response: %v", err)
	}
}
