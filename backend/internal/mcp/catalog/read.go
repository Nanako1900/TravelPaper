package catalog

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/completeness"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/itinerary"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/expenses"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/payments"
	"github.com/Nanako1900/TravelPaper/backend/internal/rules"
)

func read(ctx context.Context, e *changes.Engine, actor core.Actor, name string, args core.Data) (changes.Result, error) {
	load := e.Read
	switch name {
	case "get_rules":
		if args.String("country") != "jp" {
			return changes.Result{}, &core.Error{Code: core.NotFound}
		}
		return changes.Result{Status: 200, Body: core.Object(core.Clone[any](rules.Japan()))}, nil
	case "list_books":
		return library(ctx, e, actor, args)
	case "get_activity":
		load = e.ReadHistory
	case "list_snapshots", "compare_versions":
		load = e.ReadSnapshots
	}
	var body core.Data
	err := load(ctx, actor, args.String("book_id"), func(v *changes.View) error {
		var err error
		body, err = query(v, name, args)
		return err
	})
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 200, Body: body}, nil
}

func query(v *changes.View, name string, args core.Data) (core.Data, error) {
	switch name {
	case "list_inbox":
		return listInbox(v, args)
	case "get_book":
		return books.Overview(v)
	case "check_book":
		return completeness.Check(v, args.String("date"))
	case "get_day":
		day, err := itinerary.Day(v, args.String("date"))
		if err == nil {
			day["journals"] = book.Journals(v, args.String("date"))
		}
		return day, err
	case "list_bookings":
		rows, err := bookings.List(v)
		if err != nil {
			return nil, err
		}
		if status := args.String("status"); status != "" {
			rows = slices.DeleteFunc(rows, func(row core.Data) bool { return row["status"] != status })
		}
		return page(rows, args)
	case "list_expenses":
		filter := maps.Clone(args)
		for _, key := range []string{"book_id", "cursor", "limit"} {
			delete(filter, key)
		}
		rows, err := expenses.List(v, filter)
		if err != nil {
			return nil, err
		}
		return page(rows, args)
	case "get_balances":
		return balances(v)
	case "list_tax_refunds":
		return refunds(v, args)
	case "list_pages":
		rows := book.ListPages(v)
		for _, row := range rows {
			delete(row, "body_md")
		}
		return page(rows, args)
	case "get_page":
		return book.GetPage(v, args.String("page_id"))
	case "search":
		return search(v, args)
	}
	return activity(v, name, args)
}

func activity(v *changes.View, name string, args core.Data) (core.Data, error) {
	switch name {
	case "get_activity":
		if group := args.String("change_set_id"); group != "" {
			return v.Change(group)
		}
		return v.Changes(args.String("cursor"), limit(args), args.String("status"))
	case "list_snapshots":
		return history.List(v, args.String("cursor"), limit(args))
	case "compare_versions":
		return history.Compare(v, args.String("from"), args.String("to"), args.Bool("via_ai_only"))
	}
	return nil, core.Invalid("tool")
}

func library(ctx context.Context, e *changes.Engine, actor core.Actor, args core.Data) (changes.Result, error) {
	rows := []core.Data{}
	times := map[string]time.Time{}
	err := e.Books(ctx, actor, false, func(v *changes.View) error {
		b := v.Book()
		if b.DeletedAt != nil {
			return nil
		}
		row, err := books.Entry(v)
		if err != nil {
			return err
		}
		times[v.BookID] = b.UpdatedAt
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		return changes.Result{}, err
	}
	slices.SortFunc(rows, func(a, b core.Data) int {
		x, y := a.String("id"), b.String("id")
		return cmp.Or(times[y].Compare(times[x]), cmp.Compare(y, x))
	})
	data, err := page(rows, args)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 200, Body: data}, nil
}

func balances(v *changes.View) (core.Data, error) {
	body, err := ledger.Balances(v)
	if err != nil {
		return nil, err
	}
	settlement, err := ledger.Settlement(v)
	if err != nil {
		return nil, err
	}
	rates, err := payments.Rates(v)
	if err != nil {
		return nil, err
	}
	body["transfers"] = settlement["transfers"]
	maps.Copy(body, rates)
	return body, nil
}

// Page purchases instead of passport groups, which can contain arbitrarily
// many purchases. The totals are for the entire authorized report.
func refunds(v *changes.View, args core.Data) (core.Data, error) {
	report, err := ledger.TaxRefunds(v)
	if err != nil {
		return nil, err
	}
	rows := []core.Data{}
	groups, _ := report["groups"].([]core.Data)
	for _, group := range groups {
		purchases, _ := group["expenses"].([]core.Data)
		rows = append(rows, purchases...)
	}
	out, err := page(rows, args)
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"totals", "departure_date", "rules"} {
		out[key] = report[key]
	}
	return out, nil
}

func limit(args core.Data) int {
	if n, ok := core.Int64(args["limit"]); ok && n >= 1 && n <= 100 {
		return int(n)
	}
	return 20
}

func cursorKey(row core.Data) string {
	if kind := row.String("entity"); kind != "" {
		return kind + "." + cmp.Or(row.String("entity_id"), row.String("date"))
	}
	return row.String("id")
}

// Every caller filters for visibility and search criteria before pagination.
// The cursor never reveals an offset or ID for a row the reader cannot see.
func page(rows []core.Data, args core.Data) (core.Data, error) {
	if cursor := args.String("cursor"); cursor != "" {
		i := slices.IndexFunc(rows, func(row core.Data) bool { return cursorKey(row) == cursor })
		if i < 0 {
			return nil, core.Invalid("cursor")
		}
		rows = rows[i+1:]
	}
	var next any
	if n := limit(args); len(rows) > n {
		rows = rows[:n]
		next = cursorKey(rows[n-1])
	}
	return core.Data{"items": rows, "next_cursor": next}, nil
}
