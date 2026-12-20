package web

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func registerLedger(e *changes.Engine) {
	expenses.Register(e)
	payments.Register(e)
	e.CheckSettlement(func(v *changes.View) (bool, error) {
		result, err := ledger.Settlement(v)
		return result.Bool("settled"), err
	})
}

func (a API) ledgerRoutes(r *server.Routes) {
	const expense = bookPath + "/expenses/{expense_id}"
	r.Handle("GET", bookPath+"/expenses", a.read(listExpenses))
	r.Handle("POST", bookPath+"/expenses", a.write("createExpense", "", noMatch, requiredObject))
	r.Handle("GET", expense, a.read(func(v *changes.View, req *http.Request) (core.Data, error) {
		return expenses.Get(v, req.PathValue("expense_id"))
	}))
	r.Handle("PATCH", expense, a.write("patchExpense", "expense_id", matchRequired, requiredObject))
	r.Handle("DELETE", expense, a.write("deleteExpense", "expense_id", matchRequired, optionalObject))
	r.Handle("POST", bookPath+"/transfers", a.write("markTransferSent", "", noMatch, requiredObject))
	r.Handle("POST", bookPath+"/transfers/{transfer_id}/confirm", a.write("confirmTransfer", "transfer_id", matchRequired, optionalObject))
	r.Handle("DELETE", bookPath+"/transfers/{transfer_id}", a.write("cancelTransfer", "transfer_id", matchRequired, optionalObject))
	r.Handle("PUT", bookPath+"/rates/{currency}", a.write("setRate", "currency", matchOptional, requiredObject))
	for path, report := range map[string]func(*changes.View) (core.Data, error){
		"/balances": ledger.Balances, "/rates": payments.Rates, "/settlement": ledger.Settlement,
		"/budget": ledger.Budget, "/tax-refunds": ledger.TaxRefunds,
	} {
		r.Handle("GET", bookPath+path, a.read(func(v *changes.View, _ *http.Request) (core.Data, error) { return report(v) }))
	}
	r.HandleRaw("GET", bookPath+"/expenses.csv", http.HandlerFunc(a.expenseCSV), server.Limits{})
	r.Handle("GET", "/api/v1/rules/{country}", func(req *http.Request) (server.Result, error) {
		if req.PathValue("country") != "jp" {
			return server.Result{}, &core.Error{Code: core.NotFound}
		}
		return server.Result{Body: rules.Japan()}, nil
	})
}

func listExpenses(v *changes.View, r *http.Request) (core.Data, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, core.Invalid("query")
	}
	filter := core.Data{}
	for k, values := range q {
		if k == "cursor" || k == "limit" {
			continue
		}
		if len(values) != 1 {
			return nil, core.Invalid("query")
		}
		filter[k] = values[0]
	}
	rows, err := expenses.List(v, filter)
	if err != nil {
		return nil, err
	}
	return page(r, rows, rowID)
}

func (a API) expenseCSV(w http.ResponseWriter, r *http.Request) {
	p, err := a.principal(r)
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	var content []byte
	err = a.Engine.Read(r.Context(), p.Actor, r.PathValue("book_id"), func(v *changes.View) error {
		data, readErr := ledger.CSV(v)
		content = data
		return readErr
	})
	if err != nil {
		server.WriteError(w, r, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="expenses.csv"`)
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		if _, err = w.Write(content); err != nil {
			diagnostic.Failure(server.Logger(r), "write response", diagnostic.At("ledger", "send CSV", err))
		}
	}
}

func involved(d core.Data, me string) bool {
	e := model.Expense(d)
	for _, p := range e.Payers {
		if p.MemberID == me {
			return true
		}
	}
	for _, p := range e.Split.Parts {
		if p.MemberID == me {
			return true
		}
	}
	return false
}

func ledgerAttention(v *changes.View) []core.Data {
	me := v.Actor.MemberID
	var out []core.Data
	for _, r := range v.List("transfer") {
		if r.Data.String("status") == "sent" && r.Data.String("to_member_id") == me {
			out = append(out, alert(v, "transfer_to_confirm", "transfer", r.ID, nil, nil, r.By))
		}
	}
	previous := v.PreviousExpenses()
	for _, r := range v.List("expense") {
		before := previous[r.ID]
		if r.PrivateTo != "" || r.By == me || before == nil || !involved(before, me) && !involved(r.Data, me) {
			continue
		}
		out = append(out, alert(v, "expense_changed", "expense", r.ID, r.Data["description"], r.Data["date"], r.By))
	}
	return out
}
