package main

import (
	"log"
	"os"
	"path/filepath"

	"outletagro/data"
	"outletagro/internal/db"
	"outletagro/internal/server"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	isVercel := os.Getenv("VERCEL") != ""

	var (
		store *db.Store
		err   error
	)
	if isVercel {
		dbPath := filepath.Join(os.TempDir(), "outlet_agro.db")
		store, err = db.OpenWithSeedBytes(dbPath, data.SeedBackupJSON)
	} else {
		store, err = db.Open("data/outlet_agro.db", "data/seed_backup.json")
	}
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer store.DB.Close()

	r := server.NewRouter(store, !isVercel)

	log.Printf("Outlet Agro (Go + NobleUI) running on :%s (vercel=%v)", port, isVercel)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
