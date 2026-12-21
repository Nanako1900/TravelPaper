package ledger

import (
	"bytes"
	"encoding/csv"
	"math/big"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
)

// CSV prepares a whole authorized export before sending HTTP headers.
func CSV(v *changes.View) ([]byte, error) {
	rows, err := expenses.List(v, nil)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	w.UseCRLF = true
	columns := []string{"id", "date", "description", "category", "amount", "currency", "charged_amount", "charged_currency",
		"effective_amount", "settle_currency", "split_mode", "tax_refund_status", "payers", "participants"}
	if err = w.Write(columns); err != nil {
		return nil, diagnostic.At("ledger", "encode CSV header", err)
	}
	cur := v.Book().Data.String("settle_currency")
	names := map[string]string{}
	for _, m := range v.List("member") {
		names[m.ID] = m.Data.String("name")
	}
	for _, d := range rows {
		amount, charged := core.Object(d["amount"]), core.Object(d["charged"])
		split := core.Object(d["split"])
		record := []string{
			d.String("id"), d.String("date"), cell(d.String("description")), d.String("category"),
			decimalAmount(amount), amount.String("currency"), decimalAmount(charged), charged.String("currency"),
			decimalAmount(core.Object(d["effective"])), cur, split.String("mode"), core.Object(d["tax_refund"]).String("status"),
			nameCell(names, d["payers"]), nameCell(names, split["parts"]),
		}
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

// CSV quoting separates columns. These escapes separate names within a column.
var escapeName = strings.NewReplacer(`\`, `\\`, "、", `\、`)

func nameCell(names map[string]string, people any) string {
	rows, _ := people.([]any)
	values := make([]string, len(rows))
	for i, p := range rows {
		values[i] = escapeName.Replace(names[core.Object(p).String("member_id")])
	}
	return cell(strings.Join(values, "、"))
}

func decimalAmount(m core.Data) string {
	n, ok := core.Int64(m["amount"])
	digits, known := calc.CurrencyDigits(m.String("currency"))
	if !ok || !known {
		return ""
	}
	// Format an exact rational. Its denominator is a power of ten, so
	// the currency precision represents the full value without rounding.
	scale := int64(1)
	for range digits {
		scale *= 10
	}
	return big.NewRat(n, scale).FloatString(digits)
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
