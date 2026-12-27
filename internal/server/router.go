package server

import (
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"

	"outletagro/internal/db"
	"outletagro/internal/handlers"
	"outletagro/web"
)

func NewRouter(store *db.Store, useDiskAssets bool) *gin.Engine {
	srv := handlers.NewServer(store)

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery())

	if useDiskAssets {
		r.Static("/static", "./web/static")
		r.GET("/", func(c *gin.Context) {
			c.File("./web/templates/index.html")
		})
	} else {
		staticSub, _ := fs.Sub(web.StaticFS, "static")
		r.StaticFS("/static", http.FS(staticSub))
		r.GET("/", func(c *gin.Context) {
			c.Data(http.StatusOK, "text/html; charset=utf-8", web.IndexHTML)
		})
	}

	api := r.Group("/api")
	{
		api.POST("/login", srv.Login)
		api.POST("/logout", srv.Logout)
		api.GET("/me", srv.Me)
		api.GET("/speedtest/ping", srv.SpeedtestPing)
		api.GET("/speedtest/download", srv.SpeedtestDownload)

		auth := api.Group("")
		auth.Use(srv.RequireAuth())
		{
			auth.GET("/bootstrap", srv.Bootstrap)
			auth.POST("/admin/verify-pin", srv.VerifyAdminPIN)
			auth.PUT("/settings", srv.UpdateSettings)

			auth.POST("/categories", srv.CreateCategory)
			auth.DELETE("/categories/:name", srv.DeleteCategory)

			auth.POST("/products", srv.UpsertProduct)
			auth.DELETE("/products/:id", srv.DeleteProduct)

			auth.POST("/transactions", srv.CreateTransaction)
			auth.POST("/transactions/:id/settle", srv.SettleTransaction)
			auth.DELETE("/transactions/:id", srv.DeleteTransaction)

			auth.POST("/dana-keuangan", srv.CreateDanaKeuangan)
			auth.DELETE("/dana-keuangan/:id", srv.DeleteDanaKeuangan)

			auth.POST("/dana-taktis", srv.SaveDanaTaktis)

			auth.GET("/backup", srv.ExportBackup)
			auth.POST("/restore", srv.RestoreBackup)
			auth.GET("/reports/daily-pdf", srv.ExportDailyPDF)
			auth.GET("/reports/monthly-pdf", srv.ExportMonthlyPDF)
		}
	}

	r.NoRoute(func(c *gin.Context) {
		if len(c.Request.URL.Path) >= 4 && c.Request.URL.Path[:4] == "/api" {
			c.JSON(http.StatusNotFound, gin.H{"error": "endpoint not found"})
			return
		}
		if useDiskAssets {
			c.File("./web/templates/index.html")
			return
		}
		c.Data(http.StatusOK, "text/html; charset=utf-8", web.IndexHTML)
	})

	return r
}
