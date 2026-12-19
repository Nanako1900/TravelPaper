//go:build integration

package storage

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

func (f fixture) expense() core.Record {
	return f.record("expense", "", core.Data{
		"date": "2026-12-01", "description": nil, "category": "stay",
		"amount": core.Data{"currency": "JPY", "amount": 1200}, "charged": nil,
		"payers":  []core.Data{{"member_id": f.member, "amount": 1200}},
		"split":   core.Data{"mode": "equal", "parts": []core.Data{}},
		"item_id": nil, "booking_id": nil, "tax_refund": nil,
	})
}

func (f fixture) rate() core.Record {
	return f.record("rate", "", core.Data{"currency": "JPY", "rate": "0.0500", "_settle_currency": "CNY"})
}

func (f fixture) transfer() core.Record {
	return f.record("transfer", "", core.Data{
		"from_member_id": f.member, "to_member_id": core.NewID(), "status": "sent",
		"amount": core.Data{"currency": "CNY", "amount": 6000},
	})
}

func requireLedgerConstraint(t *testing.T, err error, step, code, constraint string) {
	t.Helper()
	if step != "" {
		wantStep(t, err, step)
	}
	wantSQLState(t, err, code)
	if pg, ok := errors.AsType[*pgconn.PgError](err); !ok || pg.ConstraintName != constraint {
		t.Fatalf("expected constraint %s", constraint)
	}
}

func rejectLedgerInsert(t *testing.T, repo state.Repository, f fixture, row core.Record, constraint string) {
	t.Helper()
	err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{row}})
	requireLedgerConstraint(t, err, "insert entity", "23514", constraint)
}

func downgradeTo(t *testing.T, pool *pgxpool.Pool, target int) {
	t.Helper()
	ctx := t.Context()
	var version int
	testdb.Require(t, pool.QueryRow(ctx, "SELECT max(version) FROM tp_schema_migrations").Scan(&version))
	for ; version > target; version-- {
		testdb.Require(t, store.Migrate(ctx, pool, "down"))
	}
	countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", target)
}

// The current repository requires the snapshot schema. Compare the full
// underlying rows while exercising versions four and five, then also
// compare repository images after reapplying all migrations.
func legacyRows(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	var rows string
	testdb.Require(t, pool.QueryRow(t.Context(), `SELECT jsonb_build_array(
		(SELECT jsonb_agg(e ORDER BY book_id, kind, entity_key) FROM tp_entities e),
		(SELECT jsonb_agg(g ORDER BY id) FROM tp_change_sets g),
		(SELECT jsonb_agg(o ORDER BY id) FROM tp_operations o),
		(SELECT jsonb_agg(r ORDER BY original_op_id) FROM tp_reversals r),
		(SELECT jsonb_agg(t ORDER BY id) FROM tp_trash t),
		(SELECT jsonb_agg(k ORDER BY actor_scope, key_hash) FROM tp_idempotency_keys k)
	)::text`).Scan(&rows))
	return rows
}

func TestLedgerMigrationDownToFourPreservesCoreAndReplay(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History, f.Replay = true, fingerprint()
	memo := &state.Memo{Request: f.Replay.Request, Status: 204, MemberID: f.member}
	item := f.record("item", "", core.Data{"title": "雾川"})
	g, held := f.group(), f.group()
	operation(g, "create", nil, item)
	deleted := item
	deleted.Version, deleted.DeletedAt = 2, &f.Now
	operation(g, "delete", &item, deleted)
	operation(held, "create", nil, f.record("booking", "", core.Data{"title": "星原"}))
	held.Status, held.Pending, held.Ops = "held", held.Ops, nil
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{item, deleted}, Memo: memo, AddTrash: []state.Trash{trashFor(deleted)},
		Groups: []*state.Group{g, held}, Ops: g.Ops,
	}))
	before := read(t, repo, f.Scope)
	ctx := t.Context()
	downgradeTo(t, pool, 5)
	rowsV5 := legacyRows(t, pool)
	testdb.Require(t, store.Migrate(ctx, pool, "down"))
	countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 4)
	requirePartitions(t, pool, []string{
		"tp_bookings", "tp_books", "tp_days", "tp_invites", "tp_items", "tp_legs", "tp_members",
	})
	countRows(t, pool, `SELECT count(*) FROM pg_proc WHERE pronamespace = current_schema()::regnamespace
		AND proname IN ('tp_ledger_id', 'tp_ledger_money')`, 0)
	if legacyRows(t, pool) != rowsV5 {
		t.Fatal("rolling back ledger changed an existing book, item, member or replay")
	}
	testdb.Require(t, store.Migrate(ctx, pool, "up"))
	if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
		t.Fatal("upgrading from version four changed a record or resurrected ledger entries")
	}
	rows := []core.Record{f.expense(), f.rate(), f.transfer()}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: rows}))
	img := read(t, repo, f.Scope)
	for _, r := range rows {
		if !reflect.DeepEqual(img.Records[r.Key], r) {
			t.Fatalf("%s did not round-trip after reapplying the migration", r.Kind)
		}
	}
}

func TestLedgerMigrationRefusesToStrandRecordsOrHistory(t *testing.T) {
	for _, source := range []string{"expense", "rate", "transfer", "tombstone", "history", "held", "discarded"} {
		t.Run(source, func(t *testing.T) {
			pool := testdb.New(t)
			repo := New(pool)
			f := newBook(t, repo)
			f.History = true
			var d state.Delta
			constraint := "tp_ledger_rollback_entities"
			switch source {
			case "expense":
				d.Records = []core.Record{f.expense()}
			case "rate":
				d.Records = []core.Record{f.rate()}
			case "transfer":
				d.Records = []core.Record{f.transfer()}
			case "tombstone":
				r := f.expense()
				r.DeletedAt = &f.Now
				d.Records, d.AddTrash = []core.Record{r}, []state.Trash{trashFor(r)}
			case "history":
				constraint = "tp_ledger_rollback_operations"
				g := f.group()
				operation(g, "create", nil, f.rate())
				d.Groups, d.Ops = []*state.Group{g}, g.Ops
			case "held", "discarded":
				constraint = "tp_ledger_rollback_pending"
				g := f.group()
				operation(g, "create", nil, f.record("booking", "", core.Data{"title": "星原"}))
				operation(g, "create", nil, f.expense())
				g.Status, g.Pending, g.Ops = source, g.Ops, nil
				d.Groups = []*state.Group{g}
			}
			testdb.Require(t, write(t, repo, f.Scope, &d))
			before := read(t, repo, f.Scope)
			downgradeTo(t, pool, 5)
			rowsV5 := legacyRows(t, pool)
			err := store.Migrate(t.Context(), pool, "down")
			requireLedgerConstraint(t, err, "", "23514", constraint)
			countRows(t, pool, "SELECT max(version) FROM tp_schema_migrations", 5)
			if legacyRows(t, pool) != rowsV5 {
				t.Fatal("failed ledger rollback changed stored rows")
			}
			testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
			if !reflect.DeepEqual(read(t, repo, f.Scope), before) {
				t.Fatal("failed ledger rollback changed a book or its history")
			}
		})
	}
}

func TestLedgerMigrationChecksWriterCommitAfterWaitingForLock(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	downgradeTo(t, pool, 5)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	writer, err := pool.Begin(ctx)
	testdb.Require(t, err)
	defer func() { _ = writer.Rollback(ctx) }()
	testdb.Require(t, lockBook(ctx, writer, f.BookID))
	r := f.expense()
	testdb.Require(t, save(ctx, writer, f.Scope, &state.Delta{Records: []core.Record{r}}))

	done := make(chan error, 1)
	go func() { done <- store.Migrate(ctx, pool, "down") }()
	waitForBlock(t, writer, done)
	testdb.Require(t, writer.Commit(ctx))
	requireLedgerConstraint(t, <-done, "", "23514", "tp_ledger_rollback_entities")
	countRows(t, pool, "SELECT count(*) FROM tp_expenses WHERE book_id = $1 AND entity_key = $2", 1, f.BookID, r.ID)
	testdb.Require(t, store.Migrate(ctx, pool, "up"))
	if !reflect.DeepEqual(read(t, repo, f.Scope).Records[r.Key], r) {
		t.Fatal("rollback lost the record committed while waiting for the lock")
	}
}

func TestLedgerBookForeignKeysAreDeferredAndCascadeWithinBook(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f, kept := newBook(t, repo), newBook(t, repo)
	rows := []core.Record{f.expense(), f.rate(), f.transfer()}
	missing := state.Scope{Write: true, Now: f.Now, BookID: core.NewID()}
	for _, r := range rows {
		t.Run(r.Kind, func(t *testing.T) {
			r.BookID = missing.BookID
			err := write(t, repo, missing, &state.Delta{Records: []core.Record{r}})
			wantStep(t, err, "commit book transaction")
			wantSQLState(t, err, "23503")
		})
	}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: rows}))
	keepRows := []core.Record{kept.expense(), kept.rate(), kept.transfer()}
	testdb.Require(t, write(t, repo, kept.Scope, &state.Delta{Records: keepRows}))
	before := read(t, repo, kept.Scope)
	book := read(t, repo, f.Scope).Records[core.Key{Kind: "book", ID: f.BookID}]
	book.Version, book.DeletedAt = 2, &f.Now
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{book}}))
	purgeCount(t, repo, f.Now.Add(7*24*time.Hour), 1)
	countRows(t, pool, "SELECT count(*) FROM tp_entities WHERE book_id = $1", 0, f.BookID)
	if !reflect.DeepEqual(read(t, repo, kept.Scope), before) {
		t.Fatal("cascade removed ledger data from a different book")
	}
}

func TestLedgerCanonicalIDsAndSharedOnlyRecords(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, r := range []core.Record{f.expense(), f.rate(), f.transfer()} {
		t.Run(r.Kind, func(t *testing.T) {
			table := "tp_" + r.Kind + "s"
			for _, invalid := range []string{"JPY", "0195f000-0000-4000-8000-000000000101", "0195F000-0000-7000-8000-000000000101"} {
				bad := r
				bad.ID = invalid
				rejectLedgerInsert(t, repo, f, bad, table+"_id")
			}
			if r.Kind != "expense" {
				bad := r
				bad.PrivateTo = f.UserID
				rejectLedgerInsert(t, repo, f, bad, table+"_shared")
			}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
		})
	}
}

func TestLedgerExpensePrivacyAndItemLinkSurviveDeletion(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	item := f.record("item", "", core.Data{"title": "雾川"})
	private := f.expense()
	private.PrivateTo = f.UserID
	private.Data["item_id"] = item.ID
	rejectLedgerInsert(t, repo, f, private, "tp_expenses_privacy")
	core.Object(private.Data["split"])["mode"] = "personal"
	exposed := private
	exposed.PrivateTo = ""
	rejectLedgerInsert(t, repo, f, exposed, "tp_expenses_privacy")
	linked := core.Clone(private)
	linked.Data["booking_id"] = core.NewID()
	rejectLedgerInsert(t, repo, f, linked, "tp_expenses_booking")

	removed := private
	removed.Version, removed.DeletedAt = 2, &f.Now
	f.History = true
	g := f.group()
	operation(g, "create", nil, private)
	operation(g, "delete", &private, removed)
	trash := trashFor(removed)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: []core.Record{item, private, removed}, Groups: []*state.Group{g}, Ops: g.Ops, AddTrash: []state.Trash{trash},
	}))
	img := read(t, repo, f.Scope)
	if !reflect.DeepEqual(img.Records[private.Key], removed) || !reflect.DeepEqual(img.Groups[g.ID], g) || img.Trash[trash.ID] != trash {
		t.Fatal("private account, linked item, history or deletion changed")
	}
	exposed = removed
	exposed.Version, exposed.PrivateTo = 3, ""
	err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{exposed}})
	requireLedgerConstraint(t, err, "update entity", "23514", "tp_expenses_privacy")
}

func TestLedgerExpenseRequiredFieldsAndMoney(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, tc := range []struct {
		name, field string
		value       any
	}{
		{"missing date", "date", nil},
		{"invalid date", "date", "2026-02-29"},
		{"noncanonical date", "date", "2026-2-1"},
		{"missing category", "category", nil},
		{"unknown category", "category", "unknown"},
		{"missing split", "split", nil},
		{"missing mode", "split", core.Data{"parts": []any{}}},
		{"unknown mode", "split", core.Data{"mode": "unknown", "parts": []any{}}},
		{"missing parts", "split", core.Data{"mode": "equal"}},
		{"empty payers", "payers", []any{}},
		{"non-array payers", "payers", core.Data{}},
		{"zero amount", "amount", core.Data{"currency": "JPY", "amount": 0}},
		{"missing amount", "amount", nil},
		{"missing currency", "amount", core.Data{"amount": 1200}},
		{"invalid currency", "amount", core.Data{"currency": "jpy", "amount": 1200}},
		{"missing minor units", "amount", core.Data{"currency": "JPY"}},
		{"string minor units", "amount", core.Data{"currency": "JPY", "amount": "1200"}},
		{"zero charge", "charged", core.Data{"currency": "CNY", "amount": 0}},
		{"negative charge", "charged", core.Data{"currency": "CNY", "amount": -1}},
		{"fractional charge", "charged", core.Data{"currency": "CNY", "amount": json.Number("1.5")}},
		{"excessive charge", "charged", core.Data{"currency": "CNY", "amount": json.Number("9007199254740992")}},
		{"malformed charge", "charged", 1200},
		{"extra money field", "charged", core.Data{"currency": "CNY", "amount": 1, "extra": nil}},
		{"malformed item", "item_id", "unknown"},
		{"malformed booking", "booking_id", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := f.expense()
			bad.Data[tc.field] = tc.value
			rejectLedgerInsert(t, repo, f, bad, "tp_expenses_"+strings.TrimSuffix(tc.field, "_id"))
		})
	}
	r := f.expense()
	r.Data["charged"] = core.Data{"currency": "CNY", "amount": json.Number("9007199254740991")}
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
	if !reflect.DeepEqual(read(t, repo, f.Scope).Records[r.Key], core.Clone(r)) {
		t.Fatal("maximum integer charge did not round-trip")
	}
}

func TestLedgerSharedSplitModesAndParticipantLimit(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, mode := range []string{"equal", "subset", "shares", "exact"} {
		t.Run(mode, func(t *testing.T) {
			parts := make([]core.Data, 12)
			for i := range parts {
				parts[i] = core.Data{"member_id": core.NewID()}
				switch mode {
				case "shares":
					parts[i]["shares"] = 1
				case "exact":
					parts[i]["amount"] = 100
				}
			}
			r := f.expense()
			r.Data["split"] = core.Data{"mode": mode, "parts": parts}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
		})
	}
	parts := make([]core.Data, 13)
	for i := range parts {
		parts[i] = core.Data{"member_id": core.NewID()}
	}
	bad := f.expense()
	bad.Data["split"] = core.Data{"mode": "subset", "parts": parts}
	rejectLedgerInsert(t, repo, f, bad, "tp_expenses_split")
}

func TestLedgerExpenseAllowsOneOrTwoPayers(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for n := 1; n <= 3; n++ {
		r := f.expense()
		payers := make([]core.Data, n)
		for i := range payers {
			payers[i] = core.Data{"member_id": core.NewID(), "amount": 1200 / n}
		}
		r.Data["payers"] = payers
		if n == 3 {
			rejectLedgerInsert(t, repo, f, r, "tp_expenses_payers")
			continue
		}
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
		if n == 2 {
			r.ID, r.PrivateTo = core.NewID(), f.UserID
			core.Object(r.Data["split"])["mode"] = "personal"
			rejectLedgerInsert(t, repo, f, r, "tp_expenses_payers")
		}
	}
}

func TestLedgerRateUsesPositiveDecimalAndTwoDistinctCurrencies(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, value := range []any{nil, "", 1, "-2", "0", "0.00", ".5", "1.", "01.0", "1e3", "1\n", "1000000000000", "0.0000000000001"} {
		bad := f.rate()
		bad.Data["rate"] = value
		rejectLedgerInsert(t, repo, f, bad, "tp_rates_value")
	}
	for _, value := range []any{nil, "jpy", "JP", "JPYY", "12A"} {
		bad := f.rate()
		bad.Data["currency"] = value
		rejectLedgerInsert(t, repo, f, bad, "tp_rates_currency")
	}
	for _, value := range []any{nil, "JPY", "cny", "CN"} {
		bad := f.rate()
		bad.Data["_settle_currency"] = value
		rejectLedgerInsert(t, repo, f, bad, "tp_rates_destination")
	}
	extra := f.rate()
	extra.Data["version"] = 1
	rejectLedgerInsert(t, repo, f, extra, "tp_rates_fields")
	r := f.rate()
	for i, value := range []string{"1", "0.000000000001", "999999999999.999999999999", "0.0500"} {
		r.Data["rate"], r.Version = value, int64(i+1)
		testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{r}}))
		if !reflect.DeepEqual(read(t, repo, f.Scope).Records[r.Key], r) {
			t.Fatal("rate lost its decimal string, entity ID or version")
		}
	}
}

func TestLedgerTransferRequiresDifferentMembersMoneyAndPersistedStatus(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	for _, tc := range []struct {
		field, constraint string
		value             any
	}{
		{"status", "status", nil},
		{"status", "status", "suggested"},
		{"status", "status", "cancelled"},
		{"from_member_id", "members", nil},
		{"to_member_id", "members", nil},
		{"from_member_id", "members", "unknown"},
		{"to_member_id", "members", f.member},
		{"amount", "amount", nil},
		{"amount", "amount", core.Data{"amount": 0, "currency": "CNY"}},
		{"amount", "amount", core.Data{"amount": -1, "currency": "CNY"}},
		{"version", "fields", 1},
	} {
		bad := f.transfer()
		bad.Data[tc.field] = tc.value
		rejectLedgerInsert(t, repo, f, bad, "tp_transfers_"+tc.constraint)
	}
	sent := f.transfer()
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{sent}}))
	if !reflect.DeepEqual(read(t, repo, f.Scope).Records[sent.Key], sent) {
		t.Fatal("sent transfer lost its amount or participants")
	}
	confirmed := core.Clone(sent)
	confirmed.Data["status"], confirmed.Version = "confirmed", 2
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{confirmed}}))
	if !reflect.DeepEqual(read(t, repo, f.Scope).Records[sent.Key], confirmed) {
		t.Fatal("confirmation changed the transfer identity or failed to persist its version")
	}
}

func TestLedgerLiveBookingAndCurrencyAreUniquePerBook(t *testing.T) {
	repo := New(testdb.New(t))
	f, other := newBook(t, repo), newBook(t, repo)
	booking := core.NewID()
	for _, tc := range []struct {
		row, otherRow core.Record
		constraint    string
	}{
		{f.expense(), other.expense(), "tp_expenses_live_booking"},
		{f.rate(), other.rate(), "tp_rates_currency_key"},
	} {
		t.Run(tc.row.Kind, func(t *testing.T) {
			if tc.row.Kind == "expense" {
				tc.row.Data["booking_id"], tc.otherRow.Data["booking_id"] = booking, booking
			}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{tc.row}}))
			testdb.Require(t, write(t, repo, other.Scope, &state.Delta{Records: []core.Record{tc.otherRow}}))
			next := tc.row
			next.ID = core.NewID()
			err := write(t, repo, f.Scope, &state.Delta{Records: []core.Record{next}})
			requireLedgerConstraint(t, err, "insert entity", "23505", tc.constraint)
			tombstone := tc.row
			tombstone.Version, tombstone.DeletedAt = 2, &f.Now
			if tc.row.Kind == "rate" {
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{tombstone}}))
				err = write(t, repo, f.Scope, &state.Delta{Records: []core.Record{next}})
				requireLedgerConstraint(t, err, "insert entity", "23505", tc.constraint)

				restore := tc.row
				restore.Version = 3
				testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{restore}}))
				if !reflect.DeepEqual(read(t, repo, f.Scope).Records[tc.row.Key], restore) {
					t.Fatal("currency version lost after purge")
				}
				return
			}
			testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{tombstone, next}}))
			restore := tc.row
			restore.Version = 3
			err = write(t, repo, f.Scope, &state.Delta{Records: []core.Record{restore}})
			requireLedgerConstraint(t, err, "update entity", "23505", tc.constraint)
			img := read(t, repo, f.Scope)
			if !reflect.DeepEqual(img.Records[next.Key], next) || !reflect.DeepEqual(img.Records[tombstone.Key], tombstone) {
				t.Fatal("failed restoration disturbed an existing replacement or tombstone")
			}
		})
	}
}

func TestRateVersionSurvivesPurgeWhileOtherTombstonesExpire(t *testing.T) {
	repo := New(testdb.New(t))
	f := newBook(t, repo)
	rate, transfer := f.rate(), f.transfer()
	rate.DeletedAt, transfer.DeletedAt = &f.Now, &f.Now
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{rate, transfer}}))
	purgeCount(t, repo, f.Now.Add(31*24*time.Hour), 1)
	img := read(t, repo, f.Scope)
	if _, ok := img.Records[transfer.Key]; ok || !reflect.DeepEqual(img.Records[rate.Key], rate) {
		t.Fatal("lost rate version or retained expired transfer")
	}
}
