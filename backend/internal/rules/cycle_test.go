package rules

import (
	"testing"
	"time"
)

func TestGregorianCycle(t *testing.T) {
	jst := time.FixedZone("JST", 9*3600)
	for d := time.Date(2000, 1, 1, 0, 0, 0, 0, jst); d.Year() < 2400; d = d.Add(24 * time.Hour) {
		input := d.Format(time.DateOnly)
		y, m, day := d.Date()
		sale := time.Date(y, m-1, day, 10, 0, 0, 0, jst)
		if day > time.Date(y, m, 0, 0, 0, 0, 0, jst).Day() {
			sale = time.Date(y, m, 1, 10, 0, 0, 0, jst)
		}
		eki := SaleOpenings("jp.ekinet", input)
		smart := SaleOpenings("jp.smartex", input)
		annual := time.Date(y-1, m, day, 5, 30, 0, 0, jst)
		if m == 2 && day == 29 {
			annual = time.Date(y-1, 3, 1, 5, 30, 0, 0, jst)
		}
		if len(eki) != 2 || len(smart) != 2 || !eki[0].Equal(sale.Add(-(7*24-4)*time.Hour)) || !eki[1].Equal(sale) || !smart[0].Equal(annual) || !smart[1].Equal(sale) {
			t.Fatalf("day %s: ekinet=%v, smartex=%v, expected regular=%s annual=%s", input, eki, smart, sale, annual)
		}
	}
}
