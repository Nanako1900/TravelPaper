package books

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestSettlementCurrencyLocksOnSharedLedgerAndOnReversal(t *testing.T) {
	for _, kind := range []string{"rate", "transfer", "expense"} {
		t.Run(kind, func(t *testing.T) {
			f := fixture()
			changed := write(t, f, f.Request(), update(f, 1, core.Data{"settle_currency": "USD"}))
			f.Seed(kind, "", core.Data{})
			reject(t, f, f.Request(), update(f, 2, core.Data{"settle_currency": "CNY"}), core.Rule("settle_currency_locked"))
			result, err := f.Engine.Execute(t.Context(), f.Request(), changes.Command{Name: "revertChangeSet", Target: changed.GroupID})
			rows, _ := core.Object(result.Body)["results"].([]core.Data)
			if err != nil || result.GroupID != "" || len(rows) != 1 || rows[0].String("outcome") != "skipped" || book(f).Data.String("settle_currency") != "USD" {
				t.Fatal(result, err)
			}
			write(t, f, f.Request(), update(f, 2, core.Data{"settle_currency": "USD", "title": "星原"}))
		})
	}
}
func TestPrivateSpendingCannotSignalItsExistenceThroughBookSettings(t *testing.T) {
	for _, own := range []bool{true, false} {
		f := fixture()
		private := f.Seed("expense", "", core.Data{"charged": core.Data{"amount": 1, "currency": "CNY"}})
		private.PrivateTo = core.NewID()
		if own {
			private.PrivateTo = f.Actor.UserID
		}
		f.Image.Records[private.Key] = private
		write(t, f, f.Request(), update(f, 1, core.Data{"settle_currency": "USD"}))
		if book(f).Data.String("settle_currency") != "USD" {
			t.Fatal(own)
		}
	}
}
