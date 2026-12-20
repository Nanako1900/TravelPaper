// Package ledger_test compares independent implementations on the same inputs.
package ledger_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"reflect"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

type details struct {
	Effective, Pending, Estimate, Excluded *calc.Money
	Paid, Owed                             map[string]int64
}
type reference struct {
	Input       calc.Input
	Balances    []calc.Balance
	Detail      []details
	Suggestions []calc.Suggestion
	Payer       string
}

func TestLedgerMatchesFrontendEngineAndExample(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "node", "--experimental-strip-types", "reference.mjs")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	result, err := cmd.Output()
	if err != nil {
		t.Fatalf("TypeScript reference: %v %s", err, &stderr)
	}
	stream := json.NewDecoder(bytes.NewReader(result))
	count, lines, unpriced := 0, 0, 0
	for {
		var ref reference
		err = stream.Decode(&ref)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		checkLedger(t, count, ref)
		for i, e := range ref.Input.Expenses {
			tr := e.TaxRefund
			if e.Charged == nil || e.Charged.Currency != ref.Input.Settle || tr == nil || tr.Status != "refunded" || tr.Refunded == nil {
				continue
			}
			if cur := tr.Refunded.Currency; cur != ref.Input.Settle && ref.Input.Rates[cur] == "" {
				unpriced++
				if !reflect.DeepEqual(ref.Detail[i].Effective, e.Charged) {
					t.Fatalf("ledger %d expense %d lost its known charge", count, i)
				}
			}
		}
		count++
		lines += len(ref.Detail)
	}
	if count != 513 || lines != 4619 || unpriced != 18 {
		t.Fatalf("%d ledgers, %d expenses, %d charged with unpriced refunds", count, lines, unpriced)
	}
	t.Logf("matched %d ledgers (%d expenses), including sampleLedger.ts and %d charges with unpriced refunds", count, lines, unpriced)
}
func checkLedger(t *testing.T, index int, ref reference) {
	t.Helper()
	in := ref.Input
	balances, err := calc.Balances(in)
	if err != nil || !reflect.DeepEqual(balances, ref.Balances) {
		t.Fatalf("ledger %d balances: %v, %v, want %v", index, balances, err, ref.Balances)
	}
	if got := calc.SuggestedPayer(balances, in.Members); got != ref.Payer {
		t.Fatalf("ledger %d payer %s, want %s", index, got, ref.Payer)
	}
	var nets []calc.Net
	for i, m := range in.Members {
		nets = append(nets, calc.Net{MemberID: m.ID, Order: m.Order, Net: balances[i].Net})
	}
	if out := calc.SuggestTransfers(nets); !reflect.DeepEqual(out, ref.Suggestions) {
		t.Fatalf("ledger %d suggestions %v, want %v", index, out, ref.Suggestions)
	}
	if len(ref.Detail) != len(in.Expenses) {
		t.Fatal("missing detail")
	}
	for i, e := range in.Expenses {
		effective, effErr := calc.Effective(e, in.Settle, in.Rates)
		pending, pendingErr := calc.PendingRefund(e, in.Settle, in.Rates)
		if effErr != nil || pendingErr != nil {
			t.Fatal(index, i, effErr, pendingErr)
		}
		var n int64
		if effective != nil {
			n = effective.Amount
		}
		got := details{Effective: effective, Pending: pending,
			Paid: calc.PaidShares(e, n, in.Members), Owed: calc.OwedShares(e, n, in.Members, model.Active(in.Members)),
			Estimate: calc.EstimateRefund(e.Amount, "0.08"), Excluded: calc.TaxExcluded(e.Amount, "0.10")}
		if !reflect.DeepEqual(got, ref.Detail[i]) {
			t.Fatalf("ledger %d expense %d: %s, want %s", index, i, encode(got), encode(ref.Detail[i]))
		}
	}
}

func encode(x details) string {
	b, _ := json.Marshal(x)
	return string(b)
}
