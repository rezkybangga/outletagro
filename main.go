package main

import (
	"log"
	"os"

	"outletagro/internal/db"
	"outletagro/internal/server"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	store, err := db.Open("data/outlet_agro.db", "data/seed_backup.json")
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer store.DB.Close()

	r := server.NewRouter(store, true)

	log.Printf("Outlet Agro (Go + NobleUI) running on http://localhost:%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
