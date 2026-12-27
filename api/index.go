package handler

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"outletagro/data"
	"outletagro/internal/db"
	"outletagro/internal/server"
)

var (
	once   sync.Once
	router http.Handler
)

func initRouter() {
	dbPath := filepath.Join(os.TempDir(), "outlet_agro.db")
	store, err := db.OpenWithSeedBytes(dbPath, data.SeedBackupJSON)
	if err != nil {
		log.Fatalf("failed to initialize database: %v", err)
	}
	router = server.NewRouter(store, false)
}

func Handler(w http.ResponseWriter, r *http.Request) {
	once.Do(initRouter)
	router.ServeHTTP(w, r)
}
