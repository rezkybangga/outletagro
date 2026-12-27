package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"

	"outletagro/internal/models"
)

type Store struct {
	DB         *sql.DB
	isPostgres bool
}

func (s *Store) IsPostgres() bool {
	return s.isPostgres
}

func (s *Store) rebind(query string) string {
	if !s.isPostgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			fmt.Fprintf(&b, "$%d", idx)
			idx++
		} else {
			b.WriteByte(query[i])
		}
	}
	return b.String()
}

func (s *Store) exec(q string, args ...any) (sql.Result, error) {
	return s.DB.Exec(s.rebind(q), args...)
}

func (s *Store) query(q string, args ...any) (*sql.Rows, error) {
	return s.DB.Query(s.rebind(q), args...)
}

func (s *Store) queryRow(q string, args ...any) *sql.Row {
	return s.DB.QueryRow(s.rebind(q), args...)
}

func Open(dbPath, seedBackupPath string) (*Store, error) {
	var raw []byte
	if seedBackupPath != "" {
		raw, _ = os.ReadFile(seedBackupPath)
	}
	return OpenWithSeedBytes(dbPath, raw)
}

func OpenWithSeedBytes(dbPath string, seedRaw []byte) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	dsn := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)", filepath.ToSlash(dbPath))
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(1)

	s := &Store{DB: conn, isPostgres: false}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	if err := s.seedDefaultsBytes(seedRaw); err != nil {
		return nil, err
	}
	return s, nil
}

func OpenPostgres(databaseURL string, seedRaw []byte) (*Store, error) {
	conn, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(10)
	conn.SetMaxIdleConns(5)
	conn.SetConnMaxLifetime(5 * time.Minute)
	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("postgres ping failed: %w", err)
	}

	s := &Store{DB: conn, isPostgres: true}
	if err := s.migrate(); err != nil {
		return nil, err
	}
	if err := s.seedDefaultsBytes(seedRaw); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) migrate() error {
	serialPK := "INTEGER PRIMARY KEY AUTOINCREMENT"
	if s.isPostgres {
		serialPK = "SERIAL PRIMARY KEY"
	}

	stmts := []string{
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS users (
			id %s,
			email TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'admin',
			password_hash TEXT NOT NULL
		)`, serialPK),

		`CREATE TABLE IF NOT EXISTS sessions (
			token TEXT PRIMARY KEY,
			user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at BIGINT NOT NULL
		)`,

		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS categories (
			id %s,
			name TEXT NOT NULL UNIQUE
		)`, serialPK),

		`CREATE TABLE IF NOT EXISTS products (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			category TEXT NOT NULL,
			satuan TEXT NOT NULL DEFAULT 'pcs',
			price DOUBLE PRECISION NOT NULL DEFAULT 0
		)`,

		`CREATE TABLE IF NOT EXISTS transactions (
			id TEXT PRIMARY KEY,
			seq INTEGER NOT NULL DEFAULT 0,
			timestamp TEXT NOT NULL,
			date TEXT NOT NULL,
			order_date TEXT NOT NULL,
			customer TEXT NOT NULL DEFAULT '-',
			note TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL,
			payment TEXT,
			total DOUBLE PRECISION NOT NULL DEFAULT 0,
			settled_date TEXT NOT NULL DEFAULT ''
		)`,
		`CREATE INDEX IF NOT EXISTS idx_tx_date ON transactions(date)`,
		`CREATE INDEX IF NOT EXISTS idx_tx_status ON transactions(status)`,

		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS transaction_items (
			id %s,
			transaction_id TEXT NOT NULL REFERENCES transactions(id) ON DELETE CASCADE,
			item_index INTEGER NOT NULL,
			qty DOUBLE PRECISION NOT NULL DEFAULT 0,
			price DOUBLE PRECISION NOT NULL DEFAULT 0,
			total DOUBLE PRECISION NOT NULL DEFAULT 0,
			satuan TEXT NOT NULL DEFAULT 'pcs',
			category TEXT NOT NULL DEFAULT '',
			description TEXT NOT NULL DEFAULT ''
		)`, serialPK),
		`CREATE INDEX IF NOT EXISTS idx_tx_items_txid ON transaction_items(transaction_id)`,

		`CREATE TABLE IF NOT EXISTS dana_keuangan (
			id TEXT PRIMARY KEY,
			seq INTEGER NOT NULL DEFAULT 0,
			date TEXT NOT NULL,
			time TEXT NOT NULL,
			type TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			qty DOUBLE PRECISION NOT NULL DEFAULT 1,
			price DOUBLE PRECISION NOT NULL DEFAULT 0,
			nominal DOUBLE PRECISION NOT NULL DEFAULT 0,
			running_balance DOUBLE PRECISION NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_dk_seq ON dana_keuangan(seq)`,

		`CREATE TABLE IF NOT EXISTS dana_taktis_records (
			date TEXT PRIMARY KEY,
			status_setor TEXT NOT NULL DEFAULT 'BELUM_DISETOR',
			waktu_setor TEXT NOT NULL DEFAULT '',
			total_tunai_kotor DOUBLE PRECISION NOT NULL DEFAULT 0,
			total_disisihkan DOUBLE PRECISION NOT NULL DEFAULT 0,
			setoran_bersih DOUBLE PRECISION NOT NULL DEFAULT 0,
			checked_item_ids_json TEXT NOT NULL DEFAULT '[]'
		)`,
	}

	for _, st := range stmts {
		if _, err := s.DB.Exec(st); err != nil {
			return fmt.Errorf("migrate statement failed: %w", err)
		}
	}
	return nil
}

func (s *Store) seedDefaultsBytes(seedRaw []byte) error {
	var userCount int
	if err := s.queryRow(`SELECT COUNT(*) FROM users`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		hash, err := bcrypt.GenerateFromPassword([]byte("hXXurj3p"), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		_, err = s.exec(
			`INSERT INTO users (email, name, role, password_hash) VALUES (?, ?, ?, ?) ON CONFLICT (email) DO NOTHING`,
			"asmara.ridlo18@gmail.com",
			"Admin Outlet Agro",
			"admin",
			string(hash),
		)
		if err != nil {
			return err
		}
	}

	defaults := map[string]string{
		"receipt_width": "42",
		"receipt_theme": "standard",
		"admin_pin":     "asdf",
	}
	for k, v := range defaults {
		_, _ = s.exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO NOTHING`, k, v)
	}
	_, _ = s.exec(`UPDATE settings SET value = 'asdf' WHERE key = 'admin_pin' AND value = '1234'`)

	var catCount int
	_ = s.queryRow(`SELECT COUNT(*) FROM categories`).Scan(&catCount)
	if catCount == 0 {
		for _, cat := range models.FixedCategories {
			_, _ = s.exec(`INSERT INTO categories (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, cat)
		}
	}

	var prodCount, txCount int
	_ = s.queryRow(`SELECT COUNT(*) FROM products`).Scan(&prodCount)
	_ = s.queryRow(`SELECT COUNT(*) FROM transactions`).Scan(&txCount)

	if prodCount == 0 && txCount == 0 && len(seedRaw) > 0 {
		var payload models.BackupPayload
		if err := json.Unmarshal(seedRaw, &payload); err == nil {
			if err := s.RestoreBackup(payload); err != nil {
				return fmt.Errorf("seed restore failed: %w", err)
			}
			log.Printf("Seeded database (postgres=%v: %d products, %d transactions, %d kas entries, %d taktis records)",
				s.isPostgres, len(payload.Products), len(payload.Transactions), len(payload.DanaKeuangan), len(payload.DanaTaktisRecords))
		} else {
			log.Printf("Warning: could not parse seed backup: %v", err)
		}
	}
	return nil
}

// --- Users & Settings ---

func (s *Store) GetUserByEmail(email string) (*models.User, error) {
	u := &models.User{}
	err := s.queryRow(
		`SELECT id, email, name, role, password_hash FROM users WHERE LOWER(email) = LOWER(?)`,
		strings.TrimSpace(email),
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) GetUserByID(id int64) (*models.User, error) {
	u := &models.User{}
	err := s.queryRow(
		`SELECT id, email, name, role, password_hash FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) ListUsers() ([]models.User, error) {
	rows, err := s.query(`SELECT id, email, name, role, password_hash FROM users ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.User, 0)
	for rows.Next() {
		var u models.User
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) CreateUser(email, name, role, passwordHash string) (*models.User, error) {
	var id int64
	err := s.queryRow(
		`INSERT INTO users (email, name, role, password_hash) VALUES (?, ?, ?, ?) RETURNING id`,
		strings.TrimSpace(email), strings.TrimSpace(name), strings.TrimSpace(role), passwordHash,
	).Scan(&id)
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(id)
}

func (s *Store) UpdateUser(id int64, email, name, role, passwordHash string) (*models.User, error) {
	if passwordHash != "" {
		_, err := s.exec(
			`UPDATE users SET email = ?, name = ?, role = ?, password_hash = ? WHERE id = ?`,
			strings.TrimSpace(email), strings.TrimSpace(name), strings.TrimSpace(role), passwordHash, id,
		)
		if err != nil {
			return nil, err
		}
	} else {
		_, err := s.exec(
			`UPDATE users SET email = ?, name = ?, role = ? WHERE id = ?`,
			strings.TrimSpace(email), strings.TrimSpace(name), strings.TrimSpace(role), id,
		)
		if err != nil {
			return nil, err
		}
	}
	return s.GetUserByID(id)
}

func (s *Store) DeleteUser(id int64) error {
	_, err := s.exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

func (s *Store) GetSetting(key, fallback string) string {
	var val string
	if err := s.queryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&val); err != nil {
		return fallback
	}
	return val
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.exec(`INSERT INTO settings (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// --- Persistent Sessions ---

func (s *Store) CreateSession(token string, userID int64, expiresAt time.Time) error {
	_, _ = s.exec(`DELETE FROM sessions WHERE expires_at < ?`, time.Now().Unix())
	_, err := s.exec(
		`INSERT INTO sessions (token, user_id, expires_at) VALUES (?, ?, ?)`,
		token, userID, expiresAt.Unix(),
	)
	return err
}

func (s *Store) GetUserBySession(token string) (*models.User, error) {
	u := &models.User{}
	err := s.queryRow(`
		SELECT u.id, u.email, u.name, u.role, u.password_hash
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ? AND s.expires_at > ?
	`, token, time.Now().Unix()).Scan(&u.ID, &u.Email, &u.Name, &u.Role, &u.PasswordHash)
	if err != nil {
		return nil, err
	}
	return u, nil
}

func (s *Store) DeleteSession(token string) error {
	_, err := s.exec(`DELETE FROM sessions WHERE token = ?`, token)
	return err
}

// --- Categories ---

func (s *Store) ListCategories() ([]string, error) {
	rows, err := s.query(`SELECT name FROM categories ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (s *Store) AddCategory(name string) error {
	clean := strings.TrimSpace(name)
	if clean == "" {
		return fmt.Errorf("nama kategori tidak boleh kosong")
	}
	_, err := s.exec(`INSERT INTO categories (name) VALUES (?) ON CONFLICT (name) DO NOTHING`, clean)
	return err
}

func (s *Store) DeleteCategory(name string) error {
	_, err := s.exec(`DELETE FROM categories WHERE name = ?`, strings.TrimSpace(name))
	return err
}

// --- Products ---

func (s *Store) ListProducts() ([]models.Product, error) {
	rows, err := s.query(`SELECT id, name, category, satuan, price FROM products ORDER BY LOWER(name) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.Product, 0)
	for rows.Next() {
		var p models.Product
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.Satuan, &p.Price); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) UpsertProduct(p models.Product) (models.Product, error) {
	if strings.TrimSpace(p.ID) == "" {
		p.ID = fmt.Sprintf("P-%04d", rand.Intn(9000)+1000)
	}
	if strings.TrimSpace(p.Satuan) == "" {
		p.Satuan = "pcs"
	}
	_, err := s.exec(`
		INSERT INTO products (id, name, category, satuan, price)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			name = excluded.name,
			category = excluded.category,
			satuan = excluded.satuan,
			price = excluded.price
	`, p.ID, strings.TrimSpace(p.Name), strings.TrimSpace(p.Category), strings.TrimSpace(p.Satuan), p.Price)
	return p, err
}

func (s *Store) DeleteProduct(id string) error {
	_, err := s.exec(`DELETE FROM products WHERE id = ?`, id)
	return err
}

// --- Transactions ---

func (s *Store) ListTransactions() ([]models.Transaction, error) {
	rows, err := s.query(`
		SELECT id, timestamp, date, order_date, customer, note, status, payment, total, settled_date
		FROM transactions
		ORDER BY seq ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	txs := make([]models.Transaction, 0)
	idxByID := make(map[string]int)
	for rows.Next() {
		var t models.Transaction
		var pay sql.NullString
		if err := rows.Scan(&t.ID, &t.Timestamp, &t.Date, &t.OrderDate, &t.Customer, &t.Note, &t.Status, &pay, &t.Total, &t.SettledDate); err != nil {
			return nil, err
		}
		if pay.Valid {
			v := pay.String
			t.Payment = &v
		}
		t.Items = make([]models.TransactionItem, 0)
		idxByID[t.ID] = len(txs)
		txs = append(txs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	itemRows, err := s.query(`
		SELECT transaction_id, qty, price, total, satuan, category, description
		FROM transaction_items
		ORDER BY transaction_id, item_index ASC
	`)
	if err != nil {
		return nil, err
	}
	defer itemRows.Close()

	for itemRows.Next() {
		var txID string
		var it models.TransactionItem
		if err := itemRows.Scan(&txID, &it.Qty, &it.Price, &it.Total, &it.Satuan, &it.Category, &it.Description); err != nil {
			return nil, err
		}
		if idx, ok := idxByID[txID]; ok {
			txs[idx].Items = append(txs[idx].Items, it)
		}
	}
	return txs, itemRows.Err()
}

func (s *Store) GetTransaction(id string) (*models.Transaction, error) {
	var t models.Transaction
	var pay sql.NullString
	err := s.queryRow(`
		SELECT id, timestamp, date, order_date, customer, note, status, payment, total, settled_date
		FROM transactions WHERE id = ?
	`, id).Scan(&t.ID, &t.Timestamp, &t.Date, &t.OrderDate, &t.Customer, &t.Note, &t.Status, &pay, &t.Total, &t.SettledDate)
	if err != nil {
		return nil, err
	}
	if pay.Valid {
		v := pay.String
		t.Payment = &v
	}
	t.Items = make([]models.TransactionItem, 0)
	rows, err := s.query(`
		SELECT qty, price, total, satuan, category, description
		FROM transaction_items WHERE transaction_id = ? ORDER BY item_index ASC
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var it models.TransactionItem
		if err := rows.Scan(&it.Qty, &it.Price, &it.Total, &it.Satuan, &it.Category, &it.Description); err != nil {
			return nil, err
		}
		t.Items = append(t.Items, it)
	}
	return &t, rows.Err()
}

func (s *Store) CreateTransaction(t models.Transaction) (models.Transaction, error) {
	now := time.Now()
	if strings.TrimSpace(t.ID) == "" {
		t.ID = fmt.Sprintf("TRX-%06d", rand.Intn(900000)+100000)
	}
	if strings.TrimSpace(t.Timestamp) == "" {
		t.Timestamp = now.Format("15.04")
	}
	if strings.TrimSpace(t.Date) == "" {
		t.Date = now.Format("2006-01-02")
	}
	if strings.TrimSpace(t.OrderDate) == "" {
		t.OrderDate = t.Date
	}
	if strings.TrimSpace(t.Customer) == "" {
		t.Customer = "-"
	}
	if t.Status == "" {
		if t.Payment == nil || *t.Payment == "" {
			t.Status = "BELUM_BAYAR"
		} else {
			t.Status = "LUNAS"
		}
	}
	if t.Status == "BELUM_BAYAR" {
		t.Payment = nil
		t.SettledDate = ""
	}

	var total float64
	for i := range t.Items {
		if t.Items[i].Satuan == "" {
			t.Items[i].Satuan = "pcs"
		}
		if t.Items[i].Total == 0 && t.Items[i].Qty > 0 && t.Items[i].Price > 0 {
			t.Items[i].Total = t.Items[i].Qty * t.Items[i].Price
		}
		total += t.Items[i].Total
	}
	t.Total = total

	tx, err := s.DB.Begin()
	if err != nil {
		return t, err
	}
	defer tx.Rollback()

	var maxSeq int
	_ = tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM transactions`).Scan(&maxSeq)

	var payVal any
	if t.Payment != nil {
		payVal = *t.Payment
	}
	_, err = tx.Exec(s.rebind(`
		INSERT INTO transactions (id, seq, timestamp, date, order_date, customer, note, status, payment, total, settled_date)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), t.ID, maxSeq+1, t.Timestamp, t.Date, t.OrderDate, t.Customer, t.Note, t.Status, payVal, t.Total, t.SettledDate)
	if err != nil {
		return t, err
	}

	itemQ := s.rebind(`
		INSERT INTO transaction_items (transaction_id, item_index, qty, price, total, satuan, category, description)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`)
	for idx, it := range t.Items {
		_, err = tx.Exec(itemQ, t.ID, idx, it.Qty, it.Price, it.Total, it.Satuan, it.Category, it.Description)
		if err != nil {
			return t, err
		}
	}
	return t, tx.Commit()
}

func (s *Store) SettleTransaction(id, paymentMethod, settledDate string) (*models.Transaction, error) {
	if settledDate == "" {
		settledDate = time.Now().Format("2006-01-02")
	}
	_, err := s.exec(`
		UPDATE transactions
		SET status = 'LUNAS', payment = ?, date = ?, settled_date = ?
		WHERE id = ?
	`, paymentMethod, settledDate, settledDate, id)
	if err != nil {
		return nil, err
	}
	return s.GetTransaction(id)
}

func (s *Store) DeleteTransaction(id string) error {
	_, err := s.exec(`DELETE FROM transactions WHERE id = ?`, id)
	return err
}

// --- Dana Keuangan ---

func (s *Store) ListDanaKeuangan() ([]models.DanaKeuanganEntry, error) {
	rows, err := s.query(`
		SELECT id, date, time, type, note, qty, price, nominal, running_balance
		FROM dana_keuangan
		ORDER BY seq ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]models.DanaKeuanganEntry, 0)
	for rows.Next() {
		var e models.DanaKeuanganEntry
		if err := rows.Scan(&e.ID, &e.Date, &e.Time, &e.Type, &e.Note, &e.Qty, &e.Price, &e.Nominal, &e.RunningBalance); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) CreateDanaKeuangan(e models.DanaKeuanganEntry) (models.DanaKeuanganEntry, error) {
	now := time.Now()
	if strings.TrimSpace(e.ID) == "" {
		if e.Type == "Saldo Awal" {
			e.ID = "DK-INIT"
		} else {
			e.ID = fmt.Sprintf("DK-%06d", rand.Intn(900000)+100000)
		}
	}
	if strings.TrimSpace(e.Date) == "" {
		e.Date = now.Format("2006-01-02")
	}
	if strings.TrimSpace(e.Time) == "" {
		e.Time = now.Format("15.04")
	}
	if e.Qty == 0 {
		e.Qty = 1
	}
	if e.Nominal == 0 {
		e.Nominal = e.Qty * e.Price
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return e, err
	}
	defer tx.Rollback()

	var maxSeq int
	_ = tx.QueryRow(`SELECT COALESCE(MAX(seq), 0) FROM dana_keuangan`).Scan(&maxSeq)

	_, err = tx.Exec(s.rebind(`
		INSERT INTO dana_keuangan (id, seq, date, time, type, note, qty, price, nominal, running_balance)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (id) DO UPDATE SET
			date = excluded.date,
			time = excluded.time,
			type = excluded.type,
			note = excluded.note,
			qty = excluded.qty,
			price = excluded.price,
			nominal = excluded.nominal
	`), e.ID, maxSeq+1, e.Date, e.Time, e.Type, e.Note, e.Qty, e.Price, e.Nominal)
	if err != nil {
		return e, err
	}
	if err := s.recalculateBalancesTx(tx); err != nil {
		return e, err
	}
	if err := tx.Commit(); err != nil {
		return e, err
	}
	_ = s.queryRow(`SELECT running_balance FROM dana_keuangan WHERE id = ?`, e.ID).Scan(&e.RunningBalance)
	return e, nil
}

func (s *Store) DeleteDanaKeuangan(id string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(s.rebind(`DELETE FROM dana_keuangan WHERE id = ?`), id); err != nil {
		return err
	}
	if err := s.recalculateBalancesTx(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) recalculateBalancesTx(tx *sql.Tx) error {
	rows, err := tx.Query(`SELECT id, type, nominal FROM dana_keuangan ORDER BY seq ASC`)
	if err != nil {
		return err
	}
	type rowItem struct {
		id      string
		typ     string
		nominal float64
	}
	var items []rowItem
	for rows.Next() {
		var r rowItem
		if err := rows.Scan(&r.id, &r.typ, &r.nominal); err != nil {
			rows.Close()
			return err
		}
		items = append(items, r)
	}
	rows.Close()

	var balance float64
	updQ := s.rebind(`UPDATE dana_keuangan SET running_balance = ? WHERE id = ?`)
	for _, it := range items {
		switch it.typ {
		case "Saldo Awal":
			balance = it.nominal
		case "Tambah":
			balance += it.nominal
		case "Kurang":
			balance -= it.nominal
		default:
			balance += it.nominal
		}
		if _, err := tx.Exec(updQ, balance, it.id); err != nil {
			return err
		}
	}
	return nil
}

// --- Dana Taktis Records ---

func (s *Store) ListDanaTaktis() (map[string]models.DanaTaktisRecord, error) {
	rows, err := s.query(`
		SELECT date, status_setor, waktu_setor, total_tunai_kotor, total_disisihkan, setoran_bersih, checked_item_ids_json
		FROM dana_taktis_records
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]models.DanaTaktisRecord)
	for rows.Next() {
		var r models.DanaTaktisRecord
		var idsJSON string
		if err := rows.Scan(&r.Date, &r.StatusSetor, &r.WaktuSetor, &r.TotalTunaiKotor, &r.TotalDisisihkan, &r.SetoranBersih, &idsJSON); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(idsJSON), &r.CheckedItemIDs); err != nil || r.CheckedItemIDs == nil {
			r.CheckedItemIDs = []string{}
		}
		out[r.Date] = r
	}
	return out, rows.Err()
}

func (s *Store) SaveDanaTaktis(r models.DanaTaktisRecord) (models.DanaTaktisRecord, error) {
	if r.CheckedItemIDs == nil {
		r.CheckedItemIDs = []string{}
	}
	if r.StatusSetor == "" {
		r.StatusSetor = "BELUM_DISETOR"
	}
	r.SetoranBersih = r.TotalTunaiKotor - r.TotalDisisihkan
	idsBytes, _ := json.Marshal(r.CheckedItemIDs)
	_, err := s.exec(`
		INSERT INTO dana_taktis_records (date, status_setor, waktu_setor, total_tunai_kotor, total_disisihkan, setoran_bersih, checked_item_ids_json)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (date) DO UPDATE SET
			status_setor = excluded.status_setor,
			waktu_setor = excluded.waktu_setor,
			total_tunai_kotor = excluded.total_tunai_kotor,
			total_disisihkan = excluded.total_disisihkan,
			setoran_bersih = excluded.setoran_bersih,
			checked_item_ids_json = excluded.checked_item_ids_json
	`, r.Date, r.StatusSetor, r.WaktuSetor, r.TotalTunaiKotor, r.TotalDisisihkan, r.SetoranBersih, string(idsBytes))
	return r, err
}

// --- Backup & Restore ---

func (s *Store) ExportBackup() (models.BackupPayload, error) {
	products, err := s.ListProducts()
	if err != nil {
		return models.BackupPayload{}, err
	}
	txs, err := s.ListTransactions()
	if err != nil {
		return models.BackupPayload{}, err
	}
	dk, err := s.ListDanaKeuangan()
	if err != nil {
		return models.BackupPayload{}, err
	}
	dt, err := s.ListDanaTaktis()
	if err != nil {
		return models.BackupPayload{}, err
	}
	return models.BackupPayload{
		App:               "POS_Outlet_Agro",
		BackupDate:        time.Now().Format("2006-01-02"),
		Products:          products,
		Transactions:      txs,
		DanaKeuangan:      dk,
		DanaTaktisRecords: dt,
	}, nil
}

func (s *Store) RestoreBackup(p models.BackupPayload) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, tbl := range []string{"transaction_items", "transactions", "products", "dana_keuangan", "dana_taktis_records"} {
		if _, err := tx.Exec("DELETE FROM " + tbl); err != nil {
			return err
		}
	}

	// Helper to run multi-row batch inserts
	const batchSize = 150

	// 1. Products (deduplicated by ID)
	seenProd := make(map[string]bool)
	uniqueProds := make([]models.Product, 0, len(p.Products))
	for _, prod := range p.Products {
		if !seenProd[prod.ID] {
			seenProd[prod.ID] = true
			uniqueProds = append(uniqueProds, prod)
		}
	}
	for i := 0; i < len(uniqueProds); i += batchSize {
		end := i + batchSize
		if end > len(uniqueProds) {
			end = len(uniqueProds)
		}
		chunk := uniqueProds[i:end]
		var ph []string
		args := make([]any, 0, len(chunk)*5)
		for _, prod := range chunk {
			ph = append(ph, "(?, ?, ?, ?, ?)")
			args = append(args, prod.ID, prod.Name, prod.Category, prod.Satuan, prod.Price)
		}
		q := `INSERT INTO products (id, name, category, satuan, price) VALUES ` + strings.Join(ph, ",") +
			` ON CONFLICT (id) DO UPDATE SET name=excluded.name, category=excluded.category, satuan=excluded.satuan, price=excluded.price`
		if _, err := tx.Exec(s.rebind(q), args...); err != nil {
			return err
		}
	}

	// 2. Transactions + flatten items (deduplicated by ID)
	type flatItem struct {
		txID string
		idx  int
		it   models.TransactionItem
	}
	seenTx := make(map[string]bool)
	uniqueTxs := make([]models.Transaction, 0, len(p.Transactions))
	for _, tr := range p.Transactions {
		if !seenTx[tr.ID] {
			seenTx[tr.ID] = true
			uniqueTxs = append(uniqueTxs, tr)
		}
	}
	allItems := make([]flatItem, 0, len(uniqueTxs)*2)

	for i := 0; i < len(uniqueTxs); i += batchSize {
		end := i + batchSize
		if end > len(uniqueTxs) {
			end = len(uniqueTxs)
		}
		chunk := uniqueTxs[i:end]
		var ph []string
		args := make([]any, 0, len(chunk)*11)
		for offset, tr := range chunk {
			var payVal any
			if tr.Payment != nil {
				payVal = *tr.Payment
			}
			ph = append(ph, "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
			args = append(args, tr.ID, i+offset+1, tr.Timestamp, tr.Date, tr.OrderDate, tr.Customer, tr.Note, tr.Status, payVal, tr.Total, tr.SettledDate)
			for idx, it := range tr.Items {
				allItems = append(allItems, flatItem{txID: tr.ID, idx: idx, it: it})
			}
		}
		q := `INSERT INTO transactions (id, seq, timestamp, date, order_date, customer, note, status, payment, total, settled_date) VALUES ` + strings.Join(ph, ",") +
			` ON CONFLICT (id) DO UPDATE SET seq=excluded.seq, timestamp=excluded.timestamp, date=excluded.date, order_date=excluded.order_date,
			  customer=excluded.customer, note=excluded.note, status=excluded.status, payment=excluded.payment, total=excluded.total, settled_date=excluded.settled_date`
		if _, err := tx.Exec(s.rebind(q), args...); err != nil {
			return err
		}
	}

	// 3. Transaction Items
	for i := 0; i < len(allItems); i += batchSize {
		end := i + batchSize
		if end > len(allItems) {
			end = len(allItems)
		}
		chunk := allItems[i:end]
		var ph []string
		args := make([]any, 0, len(chunk)*8)
		for _, fi := range chunk {
			ph = append(ph, "(?, ?, ?, ?, ?, ?, ?, ?)")
			args = append(args, fi.txID, fi.idx, fi.it.Qty, fi.it.Price, fi.it.Total, fi.it.Satuan, fi.it.Category, fi.it.Description)
		}
		q := `INSERT INTO transaction_items (transaction_id, item_index, qty, price, total, satuan, category, description) VALUES ` + strings.Join(ph, ",")
		if _, err := tx.Exec(s.rebind(q), args...); err != nil {
			return err
		}
	}

	// 4. Dana Keuangan (deduplicated by ID)
	seenDK := make(map[string]bool)
	uniqueDK := make([]models.DanaKeuanganEntry, 0, len(p.DanaKeuangan))
	for _, e := range p.DanaKeuangan {
		if !seenDK[e.ID] {
			seenDK[e.ID] = true
			uniqueDK = append(uniqueDK, e)
		}
	}
	for i := 0; i < len(uniqueDK); i += batchSize {
		end := i + batchSize
		if end > len(uniqueDK) {
			end = len(uniqueDK)
		}
		chunk := uniqueDK[i:end]
		var ph []string
		args := make([]any, 0, len(chunk)*10)
		for offset, e := range chunk {
			ph = append(ph, "(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)")
			args = append(args, e.ID, i+offset+1, e.Date, e.Time, e.Type, e.Note, e.Qty, e.Price, e.Nominal, e.RunningBalance)
		}
		q := `INSERT INTO dana_keuangan (id, seq, date, time, type, note, qty, price, nominal, running_balance) VALUES ` + strings.Join(ph, ",") +
			` ON CONFLICT (id) DO UPDATE SET seq=excluded.seq, date=excluded.date, time=excluded.time, type=excluded.type,
			  note=excluded.note, qty=excluded.qty, price=excluded.price, nominal=excluded.nominal, running_balance=excluded.running_balance`
		if _, err := tx.Exec(s.rebind(q), args...); err != nil {
			return err
		}
	}

	// 5. Dana Taktis Records (deduplicated by date)
	type dtEntry struct {
		key string
		rec models.DanaTaktisRecord
	}
	seenDT := make(map[string]bool)
	dtList := make([]dtEntry, 0, len(p.DanaTaktisRecords))
	for k, r := range p.DanaTaktisRecords {
		key := r.Date
		if key == "" {
			key = k
		}
		if !seenDT[key] {
			seenDT[key] = true
			dtList = append(dtList, dtEntry{key: key, rec: r})
		}
	}
	for i := 0; i < len(dtList); i += batchSize {
		end := i + batchSize
		if end > len(dtList) {
			end = len(dtList)
		}
		chunk := dtList[i:end]
		var ph []string
		args := make([]any, 0, len(chunk)*7)
		for _, item := range chunk {
			ids := item.rec.CheckedItemIDs
			if ids == nil {
				ids = []string{}
			}
			idsBytes, _ := json.Marshal(ids)
			ph = append(ph, "(?, ?, ?, ?, ?, ?, ?)")
			args = append(args, item.key, item.rec.StatusSetor, item.rec.WaktuSetor, item.rec.TotalTunaiKotor, item.rec.TotalDisisihkan, item.rec.SetoranBersih, string(idsBytes))
		}
		q := `INSERT INTO dana_taktis_records (date, status_setor, waktu_setor, total_tunai_kotor, total_disisihkan, setoran_bersih, checked_item_ids_json) VALUES ` + strings.Join(ph, ",") +
			` ON CONFLICT (date) DO UPDATE SET status_setor=excluded.status_setor, waktu_setor=excluded.waktu_setor,
			  total_tunai_kotor=excluded.total_tunai_kotor, total_disisihkan=excluded.total_disisihkan,
			  setoran_bersih=excluded.setoran_bersih, checked_item_ids_json=excluded.checked_item_ids_json`
		if _, err := tx.Exec(s.rebind(q), args...); err != nil {
			return err
		}
	}

	return tx.Commit()
}
