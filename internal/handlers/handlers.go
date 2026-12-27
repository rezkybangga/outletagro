package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"outletagro/internal/db"
	"outletagro/internal/models"
)

type Server struct {
	Store    *db.Store
	mu       sync.RWMutex
	sessions map[string]models.User
}

func NewServer(store *db.Store) *Server {
	return &Server{
		Store:    store,
		sessions: make(map[string]models.User),
	}
}

func newToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Server) currentUser(c *gin.Context) (models.User, bool) {
	token, err := c.Cookie("outlet_agro_session")
	if err != nil || token == "" {
		return models.User{}, false
	}
	u, err := s.Store.GetUserBySession(token)
	if err != nil || u == nil {
		return models.User{}, false
	}
	return *u, true
}

func (s *Server) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		u, ok := s.currentUser(c)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Silakan login terlebih dahulu"})
			return
		}
		c.Set("user", u)
		c.Next()
	}
}

func (s *Server) RequireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, exists := c.Get("user")
		if !exists {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Silakan login terlebih dahulu"})
			return
		}
		u := raw.(models.User)
		if u.Role != "admin" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Akses ditolak: khusus Admin"})
			return
		}
		c.Next()
	}
}

func (s *Server) Login(c *gin.Context) {
	var req struct {
		Email      string `json:"email"`
		Password   string `json:"password"`
		RememberMe bool   `json:"rememberMe"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format request tidak valid"})
		return
	}
	u, err := s.Store.GetUserByEmail(req.Email)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Email atau password salah"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(req.Password)); err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Email atau password salah"})
		return
	}
	token := newToken()
	maxAge := 0
	expiresAt := time.Now().Add(24 * time.Hour)
	if req.RememberMe {
		maxAge = 86400 * 30 // 30 days
		expiresAt = time.Now().Add(30 * 24 * time.Hour)
	}
	if err := s.Store.CreateSession(token, u.ID, expiresAt); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyimpan sesi login"})
		return
	}

	c.SetCookie("outlet_agro_session", token, maxAge, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"user": u})
}

func (s *Server) Logout(c *gin.Context) {
	if token, err := c.Cookie("outlet_agro_session"); err == nil && token != "" {
		_ = s.Store.DeleteSession(token)
	}
	c.SetCookie("outlet_agro_session", "", -1, "/", "", false, true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) Me(c *gin.Context) {
	u, ok := s.currentUser(c)
	if !ok {
		c.JSON(http.StatusOK, gin.H{"authenticated": false})
		return
	}
	c.JSON(http.StatusOK, gin.H{"authenticated": true, "user": u})
}

func (s *Server) Bootstrap(c *gin.Context) {
	u := c.MustGet("user").(models.User)
	products, err := s.Store.ListProducts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	categories, err := s.Store.ListCategories()
	if err != nil || len(categories) == 0 {
		categories = models.FixedCategories
	}

	var txs []models.Transaction
	var dk []models.DanaKeuanganEntry
	dt := make(map[string]models.DanaTaktisRecord)
	var users []models.User

	if u.Role == "admin" {
		txs, err = s.Store.ListTransactions()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		dk, err = s.Store.ListDanaKeuangan()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		dt, err = s.Store.ListDanaTaktis()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		users, _ = s.Store.ListUsers()
	} else {
		txs = make([]models.Transaction, 0)
		dk = make([]models.DanaKeuanganEntry, 0)
		users = make([]models.User, 0)
	}

	dbEngine := "SQLite Go"
	if s.Store.IsPostgres() {
		dbEngine = "Neon PostgreSQL"
	}
	c.JSON(http.StatusOK, gin.H{
		"user":       u,
		"dbEngine":   dbEngine,
		"categories": categories,
		"settings": gin.H{
			"receiptWidth": s.Store.GetSetting("receipt_width", "42"),
			"receiptTheme": s.Store.GetSetting("receipt_theme", "standard"),
		},
		"products":          products,
		"transactions":      txs,
		"danaKeuangan":      dk,
		"danaTaktisRecords": dt,
		"users":             users,
	})
}

// --- User Management & Self Profile ---

func (s *Server) ListUsers(c *gin.Context) {
	users, err := s.Store.ListUsers()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}

func (s *Server) CreateUser(c *gin.Context) {
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || req.Name == "" || len(req.Password) < 4 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama, email, dan password (minimal 4 karakter) wajib diisi"})
		return
	}
	if req.Role != "admin" && req.Role != "kasir" {
		req.Role = "kasir"
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengenkripsi password"})
		return
	}
	created, err := s.Store.CreateUser(req.Email, req.Name, req.Role, string(hash))
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "Email sudah terdaftar"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	users, _ := s.Store.ListUsers()
	c.JSON(http.StatusOK, gin.H{"user": created, "users": users})
}

func (s *Server) UpdateUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID user tidak valid"})
		return
	}
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama dan email wajib diisi"})
		return
	}
	if req.Role != "admin" && req.Role != "kasir" {
		req.Role = "kasir"
	}
	var passHash string
	if strings.TrimSpace(req.Password) != "" {
		if len(req.Password) < 4 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password minimal 4 karakter"})
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengenkripsi password"})
			return
		}
		passHash = string(h)
	}
	updated, err := s.Store.UpdateUser(id, req.Email, req.Name, req.Role, passHash)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "Email sudah digunakan user lain"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	users, _ := s.Store.ListUsers()
	c.JSON(http.StatusOK, gin.H{"user": updated, "users": users})
}

func (s *Server) DeleteUser(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID user tidak valid"})
		return
	}
	me := c.MustGet("user").(models.User)
	if me.ID == id {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Tidak bisa menghapus akun Anda sendiri"})
		return
	}
	if err := s.Store.DeleteUser(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	users, _ := s.Store.ListUsers()
	c.JSON(http.StatusOK, gin.H{"ok": true, "users": users})
}

func (s *Server) UpdateSelfProfile(c *gin.Context) {
	me := c.MustGet("user").(models.User)
	var req struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Data tidak valid"})
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Name = strings.TrimSpace(req.Name)
	if req.Email == "" || req.Name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama dan email wajib diisi"})
		return
	}
	var passHash string
	if strings.TrimSpace(req.Password) != "" {
		if len(req.Password) < 4 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Password minimal 4 karakter"})
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal mengenkripsi password"})
			return
		}
		passHash = string(h)
	}
	// Preserve existing role (kasir cannot escalate to admin)
	updated, err := s.Store.UpdateUser(me.ID, req.Email, req.Name, me.Role, passHash)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "Email sudah digunakan user lain"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func (s *Server) VerifyAdminPIN(c *gin.Context) {
	var req struct {
		PIN string `json:"pin"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "PIN tidak valid"})
		return
	}
	expected := s.Store.GetSetting("admin_pin", "asdf")
	if strings.TrimSpace(req.PIN) != expected {
		c.JSON(http.StatusForbidden, gin.H{"error": "PIN Admin salah"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) UpdateSettings(c *gin.Context) {
	var req struct {
		ReceiptWidth string `json:"receiptWidth"`
		ReceiptTheme string `json:"receiptTheme"`
		AdminPIN     string `json:"adminPin"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.ReceiptWidth != "" {
		_ = s.Store.SetSetting("receipt_width", req.ReceiptWidth)
	}
	if req.ReceiptTheme == "standard" || req.ReceiptTheme == "modern" || req.ReceiptTheme == "pro" {
		_ = s.Store.SetSetting("receipt_theme", req.ReceiptTheme)
	}
	if strings.TrimSpace(req.AdminPIN) != "" {
		_ = s.Store.SetSetting("admin_pin", strings.TrimSpace(req.AdminPIN))
	}
	c.JSON(http.StatusOK, gin.H{
		"receiptWidth": s.Store.GetSetting("receipt_width", "42"),
		"receiptTheme": s.Store.GetSetting("receipt_theme", "standard"),
	})
}

// --- Categories ---

func (s *Server) CreateCategory(c *gin.Context) {
	var req struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama kategori wajib diisi"})
		return
	}
	if err := s.Store.AddCategory(req.Name); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cats, _ := s.Store.ListCategories()
	c.JSON(http.StatusOK, gin.H{"categories": cats})
}

func (s *Server) DeleteCategory(c *gin.Context) {
	if err := s.Store.DeleteCategory(c.Param("name")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	cats, _ := s.Store.ListCategories()
	c.JSON(http.StatusOK, gin.H{"categories": cats})
}

// --- Products ---

func (s *Server) UpsertProduct(c *gin.Context) {
	var p models.Product
	if err := c.ShouldBindJSON(&p); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if strings.TrimSpace(p.Name) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nama produk wajib diisi"})
		return
	}
	saved, err := s.Store.UpsertProduct(p)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (s *Server) DeleteProduct(c *gin.Context) {
	if err := s.Store.DeleteProduct(c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Transactions ---

func (s *Server) CreateTransaction(c *gin.Context) {
	var t models.Transaction
	if err := c.ShouldBindJSON(&t); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(t.Items) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Minimal 1 item transaksi wajib diisi"})
		return
	}
	saved, err := s.Store.CreateTransaction(t)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

func (s *Server) SettleTransaction(c *gin.Context) {
	var req struct {
		Payment     string `json:"payment"`
		SettledDate string `json:"settledDate"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Payment != "Tunai" && req.Payment != "QRIS" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Metode pembayaran harus Tunai atau QRIS"})
		return
	}
	updated, err := s.Store.SettleTransaction(c.Param("id"), req.Payment, req.SettledDate)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, updated)
}

func (s *Server) DeleteTransaction(c *gin.Context) {
	if err := s.Store.DeleteTransaction(c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// --- Dana Keuangan ---

func (s *Server) CreateDanaKeuangan(c *gin.Context) {
	var e models.DanaKeuanganEntry
	if err := c.ShouldBindJSON(&e); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	saved, err := s.Store.CreateDanaKeuangan(e)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	all, _ := s.Store.ListDanaKeuangan()
	c.JSON(http.StatusOK, gin.H{"entry": saved, "danaKeuangan": all})
}

func (s *Server) DeleteDanaKeuangan(c *gin.Context) {
	if err := s.Store.DeleteDanaKeuangan(c.Param("id")); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	all, _ := s.Store.ListDanaKeuangan()
	c.JSON(http.StatusOK, gin.H{"ok": true, "danaKeuangan": all})
}

// --- Dana Taktis ---

func (s *Server) SaveDanaTaktis(c *gin.Context) {
	var r models.DanaTaktisRecord
	if err := c.ShouldBindJSON(&r); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	saved, err := s.Store.SaveDanaTaktis(r)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, saved)
}

// --- Backup & Restore ---

func (s *Server) ExportBackup(c *gin.Context) {
	payload, err := s.Store.ExportBackup()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	filename := fmt.Sprintf("Backup_Outlet_%s.json", time.Now().Format("2006-01-02"))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(c.Writer)
	enc.SetIndent("", "  ")
	_ = enc.Encode(payload)
}

func (s *Server) RestoreBackup(c *gin.Context) {
	var raw []byte
	var err error
	if file, _, ferr := c.Request.FormFile("file"); ferr == nil {
		defer file.Close()
		raw, err = io.ReadAll(file)
	} else {
		raw, err = io.ReadAll(c.Request.Body)
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Gagal membaca file backup"})
		return
	}
	var payload models.BackupPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Format JSON backup tidak valid: " + err.Error()})
		return
	}
	if err := s.Store.RestoreBackup(payload); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal restore database: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"ok":           true,
		"products":     len(payload.Products),
		"transactions": len(payload.Transactions),
		"danaKeuangan": len(payload.DanaKeuangan),
		"danaTaktis":   len(payload.DanaTaktisRecords),
	})
}

// --- Bandwidth Speedtest ---

func (s *Server) SpeedtestPing(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.String(http.StatusOK, "pong")
}

func (s *Server) SpeedtestDownload(c *gin.Context) {
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate")
	c.Header("Content-Type", "application/octet-stream")
	// 512 KB payload for fast, accurate throughput measurement
	const size = 512 * 1024
	buf := make([]byte, size)
	for i := 0; i < size; i++ {
		buf[i] = byte((i*31 + 17) & 0xFF)
	}
	c.Data(http.StatusOK, "application/octet-stream", buf)
}
