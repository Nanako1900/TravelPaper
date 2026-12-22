package web

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
	"github.com/Nanako1900/TravelPaper/backend/internal/session"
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
	r.Handle("GET", expense, a.detail("expense_id", expenses.Get))
	r.Handle("PATCH", expense, a.write("patchExpense", "expense_id", matchRequired, requiredObject))
	r.Handle("DELETE", expense, a.write("deleteExpense", "expense_id", matchRequired, optionalObject))
	r.Handle("POST", bookPath+"/transfers", a.write("markTransferSent", "", noMatch, requiredObject))
	r.Handle("POST", bookPath+"/transfers/received", a.write("recordTransferReceived", "", noMatch, requiredObject))
	r.Handle("POST", bookPath+"/transfers/{transfer_id}/confirm", a.write("confirmTransfer", "transfer_id", matchRequired, optionalObject))
	r.Handle("DELETE", bookPath+"/transfers/{transfer_id}", a.write("cancelTransfer", "transfer_id", matchRequired, optionalObject))
	r.Handle("PUT", bookPath+"/rates/{currency}", a.write("setRate", "currency", matchOptional, requiredObject))
	for path, report := range map[string]func(*changes.View) (core.Data, error){
		"/balances": ledger.Balances, "/rates": payments.Rates, "/settlement": ledger.Settlement,
		"/budget": ledger.Budget, "/tax-refunds": ledger.TaxRefunds,
	} {
		r.Handle("GET", bookPath+path, a.report(report))
	}
	r.HandleRaw("GET", bookPath+"/expenses.csv", stream(a.principal, a.expenseCSV), server.Limits{})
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

func (a API) expenseCSV(w http.ResponseWriter, r *http.Request, p session.Principal) error {
	var content []byte
	err := a.Engine.Read(r.Context(), p.Actor, r.PathValue("book_id"), func(v *changes.View) error {
		var readErr error
		content, readErr = ledger.CSV(v)
		return readErr
	})
	if err != nil {
		return err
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
	return nil
}

func ledgerAttention(v *changes.View, recipients alertRecipients) []core.Data {
	me := v.Actor.MemberID
	since := v.Now.Add(-7 * 24 * time.Hour)
	var out []core.Data
	for _, r := range v.List("transfer") {
		to := r.Data.String("to_member_id")
		switch r.Data.String("status") {
		case "sent":
			row := alert(v, "transfer_to_confirm", "transfer", r.ID, nil, nil, r.By)
			out = recipients.assign(out, to, row)
		case "confirmed":
			if r.Data.String("from_member_id") == me && r.By == to && r.UpdatedAt.After(since) && !r.UpdatedAt.After(v.Now) {
				out = append(out, alert(v, "transfer_received", "transfer", r.ID, nil, nil, to))
			}
		}
	}
	previous := v.PreviousExpenses()
	for _, r := range v.List("expense") {
		before := previous[r.ID]
		if r.PrivateTo != "" || r.By == me || before == nil || !expenses.Involves(before, me) && !expenses.Involves(r.Data, me) {
			continue
		}
		out = append(out, alert(v, "expense_changed", "expense", r.ID, r.Data["description"], r.Data["date"], r.By))
	}
	return out
}
