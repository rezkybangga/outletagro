package main

import (
	"log"
	"os"
	"path/filepath"

	"outletagro/data"
	"outletagro/internal/db"
	"outletagro/internal/server"
)

func firstNonEmpty(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	isVercel := os.Getenv("VERCEL") != ""
	dbURL := firstNonEmpty("DATABASE_URL", "POSTGRES_URL", "POSTGRES_PRISMA_URL", "STORAGE_DATABASE_URL", "STORAGE_POSTGRES_URL")

	var (
		store *db.Store
		err   error
	)
	if dbURL != "" {
		log.Printf("Connecting to PostgreSQL database...")
		store, err = db.OpenPostgres(dbURL, data.SeedBackupJSON)
	} else if isVercel {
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

	log.Printf("Outlet Agro (Go + NobleUI) running on :%s (vercel=%v, postgres=%v)", port, isVercel, store.IsPostgres())
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("server failed: %v", err)
	}
}
