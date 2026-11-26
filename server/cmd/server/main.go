package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"wavelength/server/internal/catalog"
	"wavelength/server/internal/server"
)

func main() {
	path := os.Getenv("WAVELENGTH_DATA")
	if path == "" {
		path = "data/question-sets.json"
	}
	cat, err := catalog.Open(path)
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{
		Addr:              ":8080",
		Handler:           server.New(cat).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("listening on %s (catalog %s)", httpServer.Addr, path)
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
