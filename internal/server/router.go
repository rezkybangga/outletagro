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
			auth.PUT("/profile", srv.UpdateSelfProfile)
			auth.POST("/transactions", srv.CreateTransaction)

			admin := auth.Group("")
			admin.Use(srv.RequireAdmin())
			{
				admin.POST("/admin/verify-pin", srv.VerifyAdminPIN)
				admin.PUT("/settings", srv.UpdateSettings)

				admin.GET("/users", srv.ListUsers)
				admin.POST("/users", srv.CreateUser)
				admin.PUT("/users/:id", srv.UpdateUser)
				admin.DELETE("/users/:id", srv.DeleteUser)

				admin.POST("/categories", srv.CreateCategory)
				admin.DELETE("/categories/:name", srv.DeleteCategory)

				admin.POST("/products", srv.UpsertProduct)
				admin.DELETE("/products/:id", srv.DeleteProduct)

				admin.POST("/transactions/:id/settle", srv.SettleTransaction)
				admin.DELETE("/transactions/:id", srv.DeleteTransaction)

				admin.POST("/dana-keuangan", srv.CreateDanaKeuangan)
				admin.DELETE("/dana-keuangan/:id", srv.DeleteDanaKeuangan)

				admin.POST("/dana-taktis", srv.SaveDanaTaktis)

				admin.GET("/backup", srv.ExportBackup)
				admin.POST("/restore", srv.RestoreBackup)
				admin.GET("/reports/daily-pdf", srv.ExportDailyPDF)
				admin.GET("/reports/monthly-pdf", srv.ExportMonthlyPDF)
			}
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
