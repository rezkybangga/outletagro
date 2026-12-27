package models

var FixedCategories = []string{
	"Produk Sayuran",
	"Produk Buah",
	"Pupuk Kompos",
	"Tanaman Hias",
	"Anggrek",
	"Kaktus",
	"Lain-lain (Sewa Stand, Praktikum)",
	"Produk Outlet",
	"Jasa Wisata Edukasi",
	"Pengelolaan Sawah",
	"Bibit Buah",
	"Bibit Tanaman Ucapan",
	"Jus Buah",
	"Sewa Kebersihan Penelitian",
}

type User struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	PasswordHash string `json:"-"`
}

type Product struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Satuan   string  `json:"satuan"`
	Price    float64 `json:"price"`
}

type TransactionItem struct {
	Qty         float64 `json:"qty"`
	Price       float64 `json:"price"`
	Total       float64 `json:"total"`
	Satuan      string  `json:"satuan"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
}

type Transaction struct {
	ID          string            `json:"id"`
	Timestamp   string            `json:"timestamp"`
	Date        string            `json:"date"`
	OrderDate   string            `json:"orderDate"`
	Customer    string            `json:"customer"`
	Note        string            `json:"note"`
	Status      string            `json:"status"`
	Payment     *string           `json:"payment"`
	Items       []TransactionItem `json:"items"`
	Total       float64           `json:"total"`
	SettledDate string            `json:"settledDate,omitempty"`
}

type DanaKeuanganEntry struct {
	ID             string  `json:"id"`
	Date           string  `json:"date"`
	Time           string  `json:"time"`
	Type           string  `json:"type"`
	Note           string  `json:"note"`
	Qty            float64 `json:"qty"`
	Price          float64 `json:"price"`
	Nominal        float64 `json:"nominal"`
	RunningBalance float64 `json:"runningBalance"`
}

type DanaTaktisRecord struct {
	Date            string   `json:"date"`
	StatusSetor     string   `json:"statusSetor"`
	WaktuSetor      string   `json:"waktuSetor"`
	TotalTunaiKotor float64  `json:"totalTunaiKotor"`
	TotalDisisihkan float64  `json:"totalDisisihkan"`
	SetoranBersih   float64  `json:"setoranBersih"`
	CheckedItemIDs  []string `json:"checkedItemIds"`
}

type BackupPayload struct {
	App               string                      `json:"app"`
	BackupDate        string                      `json:"backupDate"`
	Products          []Product                   `json:"products"`
	Transactions      []Transaction               `json:"transactions"`
	DanaKeuangan      []DanaKeuanganEntry         `json:"danaKeuangan"`
	DanaTaktisRecords map[string]DanaTaktisRecord `json:"danaTaktisRecords"`
}
