package handlers

import (
	"bytes"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-pdf/fpdf"

	"outletagro/internal/models"
)

func fmtIDR(val float64) string {
	n := int64(math.Round(val))
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte('.')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	if neg {
		return "-Rp " + b.String()
	}
	return "Rp " + b.String()
}

func fmtQtyPDF(val float64) string {
	if math.Abs(val-math.Round(val)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(val)), 10)
	}
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", val), "0"), ".")
}

func fmtTanggalID(iso string) string {
	parts := strings.Split(iso, "-")
	if len(parts) != 3 {
		return iso
	}
	months := []string{
		"Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 1 || m > 12 {
		return iso
	}
	d, _ := strconv.Atoi(parts[2])
	return fmt.Sprintf("%d %s %s", d, months[m-1], parts[0])
}

func safePDFText(s string) string {
	r := strings.NewReplacer(
		"\u2014", "-",
		"\u2013", "-",
		"\u2022", "-",
		"\u00d7", "x",
		"\u2018", "'",
		"\u2019", "'",
		"\u201c", "\"",
		"\u201d", "\"",
	)
	return r.Replace(s)
}

func (s *Server) ExportDailyPDF(c *gin.Context) {
	date := strings.TrimSpace(c.Query("date"))
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}

	allTx, err := s.Store.ListTransactions()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var txs []models.Transaction
	var totalTunai, totalQris float64
	type catStat struct {
		Name  string
		Qty   float64
		Tunai float64
		Qris  float64
		Total float64
	}
	catMap := make(map[string]*catStat)

	for _, t := range allTx {
		if t.Status != "LUNAS" || t.Date != date {
			continue
		}
		txs = append(txs, t)
		isQris := t.Payment != nil && *t.Payment == "QRIS"
		if isQris {
			totalQris += t.Total
		} else {
			totalTunai += t.Total
		}
		for _, it := range t.Items {
			k := it.Category
			if k == "" {
				k = "Lainnya"
			}
			st, ok := catMap[k]
			if !ok {
				st = &catStat{Name: k}
				catMap[k] = st
			}
			st.Qty += it.Qty
			if isQris {
				st.Qris += it.Total
			} else {
				st.Tunai += it.Total
			}
			st.Total += it.Total
		}
	}
	totalOmset := totalTunai + totalQris

	cats := make([]*catStat, 0, len(catMap))
	for _, v := range catMap {
		cats = append(cats, v)
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Total > cats[j].Total })

	// Create A4 Portrait PDF
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AliasNbPages("{nb}")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 18)

	// Footer on every page
	pdf.SetFooterFunc(func() {
		pdf.SetY(-13)
		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(14, pdf.GetY(), 196, pdf.GetY())
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(135, 5, "OutletAgro - UPA Taman Agroteknologi Universitas Jember  |  @rezkybangga 085942958582", "", 0, "L", false, 0, "")
		pdf.CellFormat(47, 5, fmt.Sprintf("Halaman %d / {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()

	// ---------- MODERN HEADER BANNER ----------
	// Top Indigo Accent Bar
	pdf.SetFillColor(101, 113, 255)
	pdf.Rect(0, 0, 210, 3.5, "F")
	// Dark Navy Header Background
	pdf.SetFillColor(12, 20, 39)
	pdf.Rect(0, 3.5, 210, 34, "F")

	// Brand Title Left
	pdf.SetXY(14, 9)
	pdf.SetFont("Helvetica", "B", 20)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(32, 8, "Outlet", "", 0, "L", false, 0, "")
	pdf.SetTextColor(101, 113, 255)
	pdf.SetFont("Helvetica", "", 20)
	pdf.CellFormat(30, 8, "Agro", "", 0, "L", false, 0, "")

	pdf.SetXY(14, 18.5)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(226, 232, 240)
	pdf.CellFormat(110, 5, "LAPORAN REKAPITULASI PENJUALAN HARIAN", "", 1, "L", false, 0, "")

	pdf.SetX(14)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(110, 4.5, "UPA Taman Agroteknologi - Universitas Jember", "", 1, "L", false, 0, "")

	// Right Meta Badge
	pdf.SetFillColor(23, 35, 64)
	pdf.RoundedRect(130, 9.5, 66, 22, 2.5, "1234", "F")
	pdf.SetXY(134, 11.5)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(58, 4, "TANGGAL REKAP", "", 1, "R", false, 0, "")

	pdf.SetX(134)
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(58, 6, fmtTanggalID(date), "", 1, "R", false, 0, "")

	pdf.SetX(134)
	pdf.SetFont("Helvetica", "", 7.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(58, 4.5, "Dicetak: "+time.Now().Format("02/01/2006 15:04"), "", 1, "R", false, 0, "")

	pdf.SetY(44)

	// ---------- 3 MODERN KPI CARDS ----------
	drawKPICard := func(x, y, w, h float64, r, g, b int, label, value, sub string) {
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(226, 232, 240)
		pdf.RoundedRect(x, y, w, h, 2, "1234", "FD")
		// Left colored accent bar
		pdf.SetFillColor(r, g, b)
		pdf.Rect(x, y, 2.2, h, "F")

		pdf.SetXY(x+5, y+3.5)
		pdf.SetFont("Helvetica", "B", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w-7, 4, label, "", 1, "L", false, 0, "")

		pdf.SetX(x + 5)
		pdf.SetFont("Helvetica", "B", 13)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w-7, 7, value, "", 1, "L", false, 0, "")

		pdf.SetX(x + 5)
		pdf.SetFont("Helvetica", "", 7.5)
		pdf.SetTextColor(r, g, b)
		pdf.CellFormat(w-7, 4, sub, "", 1, "L", false, 0, "")
	}

	cardY := pdf.GetY()
	drawKPICard(14, cardY, 58, 22, 101, 113, 255, "TOTAL OMSET LUNAS", fmtIDR(totalOmset), fmt.Sprintf("%d Transaksi Lunas", len(txs)))
	drawKPICard(76, cardY, 58, 22, 5, 163, 74, "FISIK TUNAI KOTOR", fmtIDR(totalTunai), "Pembayaran Tunai / Kas")
	drawKPICard(138, cardY, 58, 22, 14, 165, 233, "PEMBAYARAN QRIS", fmtIDR(totalQris), "Masuk Rekening Non-Tunai")

	pdf.SetY(cardY + 29)

	// ---------- SECTION 1: PER KATEGORI / DIVISI ----------
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(182, 6, "1. Ringkasan Pemasukan Per Divisi / Kategori", "", 1, "L", false, 0, "")
	pdf.Ln(1)

	// Table Header
	catCols := []float64{62, 18, 30, 30, 28, 14}
	catHeaders := []string{"Divisi / Kategori", "Qty", "Tunai (Rp)", "QRIS (Rp)", "Total (Rp)", "Porsi"}
	catAligns := []string{"L", "R", "R", "R", "R", "R"}

	pdf.SetFillColor(101, 113, 255)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 8.5)
	for i, h := range catHeaders {
		pdf.CellFormat(catCols[i], 7.5, h, "", 0, catAligns[i], true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetDrawColor(226, 232, 240)
	if len(cats) == 0 {
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(182, 8, "Belum ada transaksi lunas pada tanggal ini.", "B", 1, "C", false, 0, "")
	} else {
		var totQty float64
		for idx, ct := range cats {
			totQty += ct.Qty
			pct := 0.0
			if totalOmset > 0 {
				pct = (ct.Total / totalOmset) * 100
			}
			if idx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.SetTextColor(30, 41, 59)
			vals := []string{
				safePDFText(ct.Name),
				fmtQtyPDF(ct.Qty),
				fmtIDR(ct.Tunai),
				fmtIDR(ct.Qris),
				fmtIDR(ct.Total),
				fmt.Sprintf("%.1f%%", pct),
			}
			for i, v := range vals {
				pdf.CellFormat(catCols[i], 6.8, v, "B", 0, catAligns[i], true, 0, "")
			}
			pdf.Ln(-1)
		}
		// Total Row
		pdf.SetFillColor(238, 240, 255)
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		totVals := []string{"TOTAL KESELURUHAN", fmtQtyPDF(totQty), fmtIDR(totalTunai), fmtIDR(totalQris), fmtIDR(totalOmset), "100%"}
		for i, v := range totVals {
			pdf.CellFormat(catCols[i], 7.5, v, "TB", 0, catAligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}

	pdf.Ln(7)

	// ---------- SECTION 2: RINCIAN NOTA TRANSAKSI ----------
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(182, 6, "2. Rincian Nota Transaksi Masuk", "", 1, "L", false, 0, "")
	pdf.Ln(1)

	txCols := []float64{8, 24, 34, 72, 16, 28}
	txHeaders := []string{"No", "ID / Jam", "Pembeli & Ket.", "Rincian Item", "Bayar", "Total (Rp)"}
	txAligns := []string{"C", "L", "L", "L", "C", "R"}

	drawTxHeader := func() {
		pdf.SetFillColor(12, 20, 39)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 8)
		for i, h := range txHeaders {
			pdf.CellFormat(txCols[i], 7.5, h, "", 0, txAligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}
	drawTxHeader()

	pdf.SetFont("Helvetica", "", 8)
	pdf.SetDrawColor(226, 232, 240)
	if len(txs) == 0 {
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(182, 8, "Belum ada nota transaksi masuk pada tanggal ini.", "B", 1, "C", false, 0, "")
	} else {
		for idx, t := range txs {
			custText := safePDFText(t.Customer)
			if strings.TrimSpace(t.Note) != "" {
				custText += "\nKet: " + safePDFText(t.Note)
			}
			var itemLines []string
			for _, it := range t.Items {
				itemLines = append(itemLines, fmt.Sprintf("- %s (%s %s x %s)",
					safePDFText(it.Description), fmtQtyPDF(it.Qty), safePDFText(it.Satuan), fmtIDR(it.Price)))
			}
			itemsText := strings.Join(itemLines, "\n")
			payLabel := "Tunai"
			if t.Payment != nil && *t.Payment != "" {
				payLabel = *t.Payment
			}
			idTime := fmt.Sprintf("%s\n%s", t.ID, t.Timestamp)

			// Calculate dynamic row height
			pdf.SetFont("Helvetica", "", 8)
			l1 := len(pdf.SplitLines([]byte(idTime), txCols[1]-2))
			l2 := len(pdf.SplitLines([]byte(custText), txCols[2]-2))
			l3 := len(pdf.SplitLines([]byte(itemsText), txCols[3]-2))
			maxLines := l1
			if l2 > maxLines {
				maxLines = l2
			}
			if l3 > maxLines {
				maxLines = l3
			}
			if maxLines < 1 {
				maxLines = 1
			}
			rowH := float64(maxLines)*4.4 + 3.0

			// Page break check
			if pdf.GetY()+rowH > 274 {
				pdf.AddPage()
				drawTxHeader()
				pdf.SetFont("Helvetica", "", 8)
			}

			yStart := pdf.GetY()
			xStart := 14.0
			if idx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.Rect(xStart, yStart, 182, rowH, "F")

			pdf.SetTextColor(30, 41, 59)
			// Col 0: No
			pdf.SetXY(xStart, yStart+1.5)
			pdf.CellFormat(txCols[0], 4.4, strconv.Itoa(idx+1), "", 0, "C", false, 0, "")
			// Col 1: ID / Jam
			pdf.SetXY(xStart+txCols[0]+1, yStart+1.5)
			pdf.MultiCell(txCols[1]-2, 4.4, idTime, "", "L", false)
			// Col 2: Customer
			pdf.SetXY(xStart+txCols[0]+txCols[1]+1, yStart+1.5)
			pdf.MultiCell(txCols[2]-2, 4.4, custText, "", "L", false)
			// Col 3: Items
			pdf.SetXY(xStart+txCols[0]+txCols[1]+txCols[2]+1, yStart+1.5)
			pdf.MultiCell(txCols[3]-2, 4.4, itemsText, "", "L", false)
			// Col 4: Payment
			pdf.SetXY(xStart+txCols[0]+txCols[1]+txCols[2]+txCols[3], yStart+1.5)
			if payLabel == "QRIS" {
				pdf.SetTextColor(14, 165, 233)
			} else {
				pdf.SetTextColor(5, 163, 74)
			}
			pdf.SetFont("Helvetica", "B", 8)
			pdf.CellFormat(txCols[4], 4.4, payLabel, "", 0, "C", false, 0, "")
			// Col 5: Total
			pdf.SetXY(xStart+txCols[0]+txCols[1]+txCols[2]+txCols[3]+txCols[4], yStart+1.5)
			pdf.SetTextColor(15, 23, 42)
			pdf.CellFormat(txCols[5]-1, 4.4, fmtIDR(t.Total), "", 0, "R", false, 0, "")

			// Bottom border
			pdf.SetDrawColor(226, 232, 240)
			pdf.Line(xStart, yStart+rowH, xStart+182, yStart+rowH)
			pdf.SetY(yStart + rowH)
		}

		// Grand Total Bar
		pdf.SetFillColor(238, 240, 255)
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(154, 7.5, fmt.Sprintf("TOTAL OMSET LUNAS (%d NOTA)", len(txs)), "TB", 0, "R", true, 0, "")
		pdf.CellFormat(28, 7.5, fmtIDR(totalOmset), "TB", 1, "R", true, 0, "")
	}

	// ---------- SIGNATURE BLOCK ----------
	if pdf.GetY()+34 > 274 {
		pdf.AddPage()
	}
	pdf.Ln(10)
	sigY := pdf.GetY()
	pdf.SetXY(14, sigY)
	pdf.SetFont("Helvetica", "I", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(95, 4.5, "Dokumen ini digenerate otomatis oleh Sistem POS OutletAgro.\nKontak & Layanan: @rezkybangga 085942958582", "", "L", false)

	pdf.SetXY(132, sigY)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(64, 5, "Jember, "+fmtTanggalID(date), "", 1, "C", false, 0, "")
	pdf.SetX(132)
	pdf.CellFormat(64, 4.5, "Penanggung Jawab Outlet,", "", 1, "C", false, 0, "")
	pdf.Ln(14)
	pdf.SetX(138)
	pdf.SetDrawColor(148, 163, 184)
	pdf.Line(138, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(1.5)
	pdf.SetX(132)
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.CellFormat(64, 4.5, "Admin Outlet Agro", "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat PDF: " + err.Error()})
		return
	}

	filename := fmt.Sprintf("Rekap_Harian_OutletAgro_%s.pdf", date)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Content-Type", "application/pdf")
	c.Data(http.StatusOK, "application/pdf", buf.Bytes())
}

func fmtBulanID(ym string) string {
	parts := strings.Split(ym, "-")
	if len(parts) != 2 {
		return ym
	}
	months := []string{
		"Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember",
	}
	m, err := strconv.Atoi(parts[1])
	if err != nil || m < 1 || m > 12 {
		return ym
	}
	return fmt.Sprintf("%s %s", months[m-1], parts[0])
}

func (s *Server) ExportMonthlyPDF(c *gin.Context) {
	ym := strings.TrimSpace(c.Query("month"))
	if ym == "" {
		ym = time.Now().Format("2006-01")
	}

	allTx, err := s.Store.ListTransactions()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	var txs []models.Transaction
	var totalTunai, totalQris float64

	type catStat struct {
		Name  string
		Qty   float64
		Tunai float64
		Qris  float64
		Total float64
	}
	type dayStat struct {
		Date  string
		Count int
		Tunai float64
		Qris  float64
		Total float64
	}
	catMap := make(map[string]*catStat)
	dayMap := make(map[string]*dayStat)

	for _, t := range allTx {
		if t.Status != "LUNAS" || !strings.HasPrefix(t.Date, ym) {
			continue
		}
		txs = append(txs, t)
		isQris := t.Payment != nil && *t.Payment == "QRIS"
		if isQris {
			totalQris += t.Total
		} else {
			totalTunai += t.Total
		}

		ds, ok := dayMap[t.Date]
		if !ok {
			ds = &dayStat{Date: t.Date}
			dayMap[t.Date] = ds
		}
		ds.Count++
		if isQris {
			ds.Qris += t.Total
		} else {
			ds.Tunai += t.Total
		}
		ds.Total += t.Total

		for _, it := range t.Items {
			k := it.Category
			if k == "" {
				k = "Lainnya"
			}
			st, ok := catMap[k]
			if !ok {
				st = &catStat{Name: k}
				catMap[k] = st
			}
			st.Qty += it.Qty
			if isQris {
				st.Qris += it.Total
			} else {
				st.Tunai += it.Total
			}
			st.Total += it.Total
		}
	}

	totalOmset := totalTunai + totalQris
	activeDays := len(dayMap)
	avgOmset := 0.0
	if activeDays > 0 {
		avgOmset = totalOmset / float64(activeDays)
	}

	cats := make([]*catStat, 0, len(catMap))
	for _, v := range catMap {
		cats = append(cats, v)
	}
	sort.Slice(cats, func(i, j int) bool { return cats[i].Total > cats[j].Total })

	days := make([]*dayStat, 0, len(dayMap))
	for _, v := range dayMap {
		days = append(days, v)
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AliasNbPages("{nb}")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 18)

	pdf.SetFooterFunc(func() {
		pdf.SetY(-13)
		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(14, pdf.GetY(), 196, pdf.GetY())
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(135, 5, "OutletAgro - UPA Taman Agroteknologi Universitas Jember  |  @rezkybangga 085942958582", "", 0, "L", false, 0, "")
		pdf.CellFormat(47, 5, fmt.Sprintf("Halaman %d / {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()

	// ---------- MODERN HEADER BANNER ----------
	pdf.SetFillColor(101, 113, 255)
	pdf.Rect(0, 0, 210, 3.5, "F")
	pdf.SetFillColor(12, 20, 39)
	pdf.Rect(0, 3.5, 210, 34, "F")

	pdf.SetXY(14, 9)
	pdf.SetFont("Helvetica", "B", 20)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(32, 8, "Outlet", "", 0, "L", false, 0, "")
	pdf.SetTextColor(101, 113, 255)
	pdf.SetFont("Helvetica", "", 20)
	pdf.CellFormat(30, 8, "Agro", "", 0, "L", false, 0, "")

	pdf.SetXY(14, 18.5)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(226, 232, 240)
	pdf.CellFormat(110, 5, "LAPORAN REKAPITULASI PENJUALAN BULANAN", "", 1, "L", false, 0, "")

	pdf.SetX(14)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(110, 4.5, "UPA Taman Agroteknologi - Universitas Jember", "", 1, "L", false, 0, "")

	pdf.SetFillColor(23, 35, 64)
	pdf.RoundedRect(130, 9.5, 66, 22, 2.5, "1234", "F")
	pdf.SetXY(134, 11.5)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(58, 4, "PERIODE BULAN", "", 1, "R", false, 0, "")

	pdf.SetX(134)
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(58, 6, fmtBulanID(ym), "", 1, "R", false, 0, "")

	pdf.SetX(134)
	pdf.SetFont("Helvetica", "", 7.5)
	pdf.SetTextColor(148, 163, 184)
	pdf.CellFormat(58, 4.5, "Dicetak: "+time.Now().Format("02/01/2006 15:04"), "", 1, "R", false, 0, "")

	pdf.SetY(44)

	// ---------- 4 MODERN KPI CARDS ----------
	drawKPICard4 := func(x, y, w, h float64, r, g, b int, label, value, sub string) {
		pdf.SetFillColor(248, 250, 252)
		pdf.SetDrawColor(226, 232, 240)
		pdf.RoundedRect(x, y, w, h, 2, "1234", "FD")
		pdf.SetFillColor(r, g, b)
		pdf.Rect(x, y, 2.0, h, "F")

		pdf.SetXY(x+4, y+3)
		pdf.SetFont("Helvetica", "B", 6.8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(w-5.5, 4, label, "", 1, "L", false, 0, "")

		pdf.SetX(x + 4)
		pdf.SetFont("Helvetica", "B", 10.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(w-5.5, 6.5, value, "", 1, "L", false, 0, "")

		pdf.SetX(x + 4)
		pdf.SetFont("Helvetica", "", 7)
		pdf.SetTextColor(r, g, b)
		pdf.CellFormat(w-5.5, 4, sub, "", 1, "L", false, 0, "")
	}

	tunaiPct := 0.0
	qrisPct := 0.0
	if totalOmset > 0 {
		tunaiPct = (totalTunai / totalOmset) * 100
		qrisPct = (totalQris / totalOmset) * 100
	}

	cardY := pdf.GetY()
	cw := 43.5
	gap := 2.66
	drawKPICard4(14, cardY, cw, 21, 101, 113, 255, "TOTAL OMSET BULAN", fmtIDR(totalOmset), fmt.Sprintf("%d Transaksi Lunas", len(txs)))
	drawKPICard4(14+(cw+gap), cardY, cw, 21, 5, 163, 74, "PEMBAYARAN TUNAI", fmtIDR(totalTunai), fmt.Sprintf("%.1f%% dari omset", tunaiPct))
	drawKPICard4(14+2*(cw+gap), cardY, cw, 21, 14, 165, 233, "PEMBAYARAN QRIS", fmtIDR(totalQris), fmt.Sprintf("%.1f%% dari omset", qrisPct))
	drawKPICard4(14+3*(cw+gap), cardY, cw, 21, 217, 119, 6, "RATA-RATA / HARI", fmtIDR(avgOmset), fmt.Sprintf("%d hari aktif", activeDays))

	pdf.SetY(cardY + 28)

	// ---------- SECTION 1: PENJUALAN PER DIVISI / KATEGORI ----------
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(182, 6, "1. Rincian Penjualan Berdasarkan Divisi / Kategori", "", 1, "L", false, 0, "")
	pdf.Ln(1)

	catCols := []float64{62, 18, 30, 30, 28, 14}
	catHeaders := []string{"Divisi / Kategori", "Qty", "Tunai (Rp)", "QRIS (Rp)", "Total (Rp)", "Porsi"}
	catAligns := []string{"L", "R", "R", "R", "R", "R"}

	pdf.SetFillColor(101, 113, 255)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 8.5)
	for i, h := range catHeaders {
		pdf.CellFormat(catCols[i], 7.5, h, "", 0, catAligns[i], true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetDrawColor(226, 232, 240)
	if len(cats) == 0 {
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(182, 8, "Belum ada transaksi lunas pada bulan ini.", "B", 1, "C", false, 0, "")
	} else {
		var totQty float64
		for idx, ct := range cats {
			totQty += ct.Qty
			pct := 0.0
			if totalOmset > 0 {
				pct = (ct.Total / totalOmset) * 100
			}
			if idx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.SetTextColor(30, 41, 59)
			vals := []string{
				safePDFText(ct.Name),
				fmtQtyPDF(ct.Qty),
				fmtIDR(ct.Tunai),
				fmtIDR(ct.Qris),
				fmtIDR(ct.Total),
				fmt.Sprintf("%.1f%%", pct),
			}
			for i, v := range vals {
				pdf.CellFormat(catCols[i], 6.8, v, "B", 0, catAligns[i], true, 0, "")
			}
			pdf.Ln(-1)
		}
		pdf.SetFillColor(238, 240, 255)
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		totVals := []string{"TOTAL KESELURUHAN", fmtQtyPDF(totQty), fmtIDR(totalTunai), fmtIDR(totalQris), fmtIDR(totalOmset), "100%"}
		for i, v := range totVals {
			pdf.CellFormat(catCols[i], 7.5, v, "TB", 0, catAligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}

	pdf.Ln(7)

	// ---------- SECTION 2: REKAPITULASI PER TANGGAL ----------
	if pdf.GetY()+30 > 274 {
		pdf.AddPage()
	}
	pdf.SetFont("Helvetica", "B", 10.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(182, 6, "2. Rekapitulasi Penjualan Harian", "", 1, "L", false, 0, "")
	pdf.Ln(1)

	dayCols := []float64{46, 22, 34, 34, 32, 14}
	dayHeaders := []string{"Tanggal", "Nota", "Tunai (Rp)", "QRIS (Rp)", "Total (Rp)", "Porsi"}
	dayAligns := []string{"L", "C", "R", "R", "R", "R"}

	drawDayHeader := func() {
		pdf.SetFillColor(12, 20, 39)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 8.5)
		for i, h := range dayHeaders {
			pdf.CellFormat(dayCols[i], 7.5, h, "", 0, dayAligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}
	drawDayHeader()

	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetDrawColor(226, 232, 240)
	if len(days) == 0 {
		pdf.SetTextColor(121, 135, 161)
		pdf.CellFormat(182, 8, "Belum ada hari operasional pada bulan ini.", "B", 1, "C", false, 0, "")
	} else {
		for idx, d := range days {
			if pdf.GetY()+8 > 274 {
				pdf.AddPage()
				drawDayHeader()
				pdf.SetFont("Helvetica", "", 8.5)
			}
			pct := 0.0
			if totalOmset > 0 {
				pct = (d.Total / totalOmset) * 100
			}
			if idx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			pdf.SetTextColor(30, 41, 59)
			vals := []string{
				fmtTanggalID(d.Date),
				fmt.Sprintf("%d nota", d.Count),
				fmtIDR(d.Tunai),
				fmtIDR(d.Qris),
				fmtIDR(d.Total),
				fmt.Sprintf("%.1f%%", pct),
			}
			for i, v := range vals {
				pdf.CellFormat(dayCols[i], 6.8, v, "B", 0, dayAligns[i], true, 0, "")
			}
			pdf.Ln(-1)
		}
		pdf.SetFillColor(238, 240, 255)
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(15, 23, 42)
		totVals := []string{
			fmt.Sprintf("TOTAL BULANAN (%d HARI)", activeDays),
			fmt.Sprintf("%d nota", len(txs)),
			fmtIDR(totalTunai),
			fmtIDR(totalQris),
			fmtIDR(totalOmset),
			"100%",
		}
		for i, v := range totVals {
			pdf.CellFormat(dayCols[i], 7.5, v, "TB", 0, dayAligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}

	// ---------- SIGNATURE BLOCK ----------
	if pdf.GetY()+34 > 274 {
		pdf.AddPage()
	}
	pdf.Ln(10)
	sigY := pdf.GetY()
	pdf.SetXY(14, sigY)
	pdf.SetFont("Helvetica", "I", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(95, 4.5, "Dokumen ini digenerate otomatis oleh Sistem POS OutletAgro.\nKontak & Layanan: @rezkybangga 085942958582", "", "L", false)

	pdf.SetXY(132, sigY)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(64, 5, "Jember, "+fmtTanggalID(time.Now().Format("2006-01-02")), "", 1, "C", false, 0, "")
	pdf.SetX(132)
	pdf.CellFormat(64, 4.5, "Penanggung Jawab Outlet,", "", 1, "C", false, 0, "")
	pdf.Ln(14)
	pdf.SetX(138)
	pdf.SetDrawColor(148, 163, 184)
	pdf.Line(138, pdf.GetY(), 190, pdf.GetY())
	pdf.Ln(1.5)
	pdf.SetX(132)
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.CellFormat(64, 4.5, "Admin Outlet Agro", "", 1, "C", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat PDF bulanan: " + err.Error()})
		return
	}

	filename := fmt.Sprintf("Rekap_Bulanan_OutletAgro_%s.pdf", ym)
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Content-Type", "application/pdf")
	c.Data(http.StatusOK, "application/pdf", buf.Bytes())
}
