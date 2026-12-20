package ledger

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
)

// CSV prepares a whole authorized export before sending HTTP headers.
func CSV(v *changes.View) ([]byte, error) {
	rows, err := expenses.List(v, nil)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	columns := []string{"id", "date", "description", "category", "amount", "currency", "charged_amount", "charged_currency", "effective_amount", "settle_currency", "split_mode", "tax_refund_status"}
	if err = w.Write(columns); err != nil {
		return nil, diagnostic.At("ledger", "encode CSV header", err)
	}
	cur := v.Book().Data.String("settle_currency")
	for _, d := range rows {
		amount, charged := core.Object(d["amount"]), core.Object(d["charged"])
		record := []string{d.String("id"), d.String("date"), cell(d.String("description")), d.String("category"), minor(amount), amount.String("currency"),
			minor(charged), charged.String("currency"), minor(core.Object(d["effective"])), cur, core.Object(d["split"]).String("mode"), core.Object(d["tax_refund"]).String("status")}
		if err = w.Write(record); err != nil {
			return nil, diagnostic.At("ledger", "encode CSV record", err)
		}
	}
	w.Flush()
	if err = w.Error(); err != nil {
		return nil, diagnostic.At("ledger", "finish CSV", err)
	}
	return buf.Bytes(), nil
}

func minor(m core.Data) string {
	n, ok := core.Int64(m["amount"])
	if !ok {
		return ""
	}
	return strconv.FormatInt(n, 10)
}

// A user-authored text cell must remain text when opened in a spreadsheet.
func cell(s string) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	for _, r := range s {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '\ufeff' {
			continue
		}
		if strings.ContainsRune("=+-@＝＋－＠", r) {
			return "'" + s
		}
		break
	}
	return s
}
