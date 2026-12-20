// Package calc computes the ledger in integer minor units. Members and
// original-currency weights are independent of storage or the current user.
package calc

// Money is a signed amount in the smallest unit of Currency.
type Money struct {
	Amount   int64  `json:"amount"`
	Currency string `json:"currency"`
}

// Member supplies the stable join order and current membership state.
type Member struct {
	ID     string `json:"id"`
	Order  int64  `json:"order"`
	Status string `json:"status"`
}

// Rates maps each foreign currency to its agreed decimal exchange rate.
type Rates map[string]string

// Payer records the original amount advanced by one person.
type Payer struct {
	MemberID string `json:"member_id"`
	Amount   int64  `json:"amount"`
}

// Part is one weight or original amount in a split.
type Part struct {
	MemberID string `json:"member_id"`
	Shares   int64  `json:"shares"`
	Amount   int64  `json:"amount"`
}

// Split holds a mode and the participants at the time of purchase.
type Split struct {
	Mode  string `json:"mode"`
	Parts []Part `json:"parts"`
}

// TaxRefund contains only the fields that can affect balances.
type TaxRefund struct {
	Status          string `json:"status"`
	EstimatedRefund Money  `json:"estimated_refund"`
	Refunded        *Money `json:"refunded"`
}

// Expense stores inputs only. Effective cost depends on current rates.
type Expense struct {
	Amount    Money      `json:"amount"`
	Charged   *Money     `json:"charged"`
	Payers    []Payer    `json:"payers"`
	Split     Split      `json:"split"`
	TaxRefund *TaxRefund `json:"tax_refund"`
}

// Transfer is a recorded payment in the settlement currency.
type Transfer struct {
	From   string `json:"from_member_id"`
	To     string `json:"to_member_id"`
	Amount Money  `json:"amount"`
	Status string `json:"status"`
}

// Input is a consistent snapshot for one book and viewer.
type Input struct {
	Members   []Member   `json:"members"`
	Settle    string     `json:"settle"`
	Rates     Rates      `json:"rates"`
	Expenses  []Expense  `json:"expenses"`
	Transfers []Transfer `json:"transfers"`
}

// Balance uses the settlement currency for every field.
type Balance struct {
	MemberID       string `json:"member_id"`
	Paid           int64  `json:"paid"`
	Owed           int64  `json:"owed"`
	Net            int64  `json:"net"`
	PendingRefunds int64  `json:"pending_refunds"`
}

// Net is positive when money is due to this member.
type Net struct {
	MemberID string `json:"member_id"`
	Net      int64  `json:"net"`
	Order    int64  `json:"order"`
}

// Suggestion is a proposed payment without a persistent ID.
type Suggestion struct {
	From   string `json:"from_member_id"`
	To     string `json:"to_member_id"`
	Amount int64  `json:"amount"`
}
