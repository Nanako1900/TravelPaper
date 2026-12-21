package books

import (
	"reflect"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // Keep IANA zones available in images without a zoneinfo directory.
	"unicode/utf8"

	"golang.org/x/text/currency"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func setting(key string) bool {
	switch key {
	case "title", "start_date", "end_date", "timezone", "local_currency", "settle_currency":
		return true
	}
	return false
}

// Keep calendar labels at UTC midnight for arithmetic. Only the conversion
// from the current instant to a local date depends on the destination zone.
type calendar struct {
	zone *time.Location
}

var zoneName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*(/[A-Za-z0-9_+.-]+)*$`)

func validate(data core.Data) (calendar, error) {
	title := data.String("title")
	if strings.TrimSpace(title) == "" || !utf8.ValidString(title) || strings.ContainsRune(title, 0) || utf8.RuneCountInString(title) > 80 {
		return calendar{}, core.Invalid("title")
	}
	first, err := time.Parse(time.DateOnly, data.String("start_date"))
	if err != nil {
		return calendar{}, core.Invalid("start_date")
	}
	last, err := time.Parse(time.DateOnly, data.String("end_date"))
	if err != nil {
		return calendar{}, core.Invalid("end_date")
	}
	if last.Before(first) || last.After(first.AddDate(0, 0, 365)) {
		return calendar{}, core.Rule("invalid_date_range")
	}
	zone := data.String("timezone")
	if len(zone) > 64 || !zoneName.MatchString(zone) || strings.Contains(zone, "/.") || zone == "Local" || zone == "localtime" ||
		zone == "posixrules" || strings.HasPrefix(zone, "right/") || strings.HasPrefix(zone, "posix/") {
		return calendar{}, core.Invalid("timezone")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return calendar{}, core.Invalid("timezone")
	}
	for _, key := range []string{"local_currency", "settle_currency"} {
		code := data.String(key)
		unit, parseErr := currency.ParseISO(code)
		if parseErr != nil || unit.String() != code {
			return calendar{}, core.Invalid(key)
		}
	}
	return calendar{zone: loc}, nil
}

func patch(v *changes.View, data, input core.Data) error {
	if len(input) == 0 {
		return core.Invalid("body")
	}
	for key, value := range input {
		if !setting(key) && key != "cover_photo_id" {
			return core.Invalid("body")
		}
		data[key] = value
	}
	if _, err := validate(data); err != nil {
		return err
	}
	return references(v, data)
}

func references(v *changes.View, data core.Data) error {
	if data["cover_photo_id"] != nil {
		id := data.String("cover_photo_id")
		if !core.ValidID(id) {
			return core.Invalid("cover_photo_id")
		}
		if err := attachments.CheckPrimary(v, "book", v.BookID, id, ""); err != nil {
			return err
		}
	}
	first, last := data.String("start_date"), data.String("end_date")
	current := v.Book().Data
	if current.String("settle_currency") != data.String("settle_currency") {
		for _, kind := range []string{"rate", "transfer", "expense"} {
			for _, r := range v.List(kind) {
				if r.PrivateTo == "" {
					return core.Rule("settle_currency_locked")
				}
			}
		}
	}
	if first <= current.String("start_date") && last >= current.String("end_date") {
		return nil
	}
	return checkContentDates(v, first, last)
}

func checkContentDates(v *changes.View, first, last string) error {
	outside := func(date string) bool { return date < first || date > last }
	for _, file := range v.List("attachment") {
		t := core.Object(file.Data["target"])
		if t.String("type") == "day" && outside(t.String("id")) {
			return core.Rule("date_outside_book")
		}
	}
	for _, item := range v.List("item") {
		if itemOutsideBook(item.Data, outside) {
			return core.Rule("date_outside_book")
		}
	}
	for _, leg := range v.List("leg") {
		if outside(leg.Data.String("date")) {
			return core.Rule("date_outside_book")
		}
	}
	for _, day := range v.List("day") {
		// Undo of a first edit leaves an empty day with a nonzero version.
		if outside(day.ID) && (day.Data["city"] != nil || day.Data["title"] != nil || day.Data["photo_id"] != nil) {
			return core.Rule("date_outside_book")
		}
	}
	for _, journal := range v.List("journal") {
		if date := journal.Data.String("date"); date != "" && outside(date) {
			return core.Rule("date_outside_book")
		}
	}
	for _, page := range v.List("page") {
		if date := page.Data.String("pinned_date"); date != "" && outside(date) {
			return core.Rule("date_outside_book")
		}
	}
	return nil
}

// Switching or cancelling a choice can restore a stay that is not currently
// visible. Keep those dates valid when the book's range shrinks.
func itemOutsideBook(item core.Data, outside func(string) bool) bool {
	stayOutside := func(option core.Data) bool {
		stay := core.Object(option["stay"])
		return stay != nil && (outside(stay.String("check_in_date")) || outside(stay.String("check_out_date")))
	}
	if outside(item.String("date")) || stayOutside(item) || stayOutside(core.Object(item["_slot"])) {
		return true
	}
	candidates, _ := item["candidates"].([]any)
	for _, candidate := range candidates {
		if stayOutside(core.Object(candidate)) {
			return true
		}
	}
	return false
}

// An inverse or a held proposal can replay a settings edit or a standalone
// archive action. It must never create, delete, restore or change consent.
func guard(v *changes.View, before *core.Record, after core.Record) error {
	if before == nil || before.DeletedAt != nil || after.DeletedAt != nil ||
		before.ID != v.BookID || after.ID != v.BookID || before.BookID != v.BookID || after.BookID != v.BookID ||
		before.PrivateTo != "" || after.PrivateTo != "" || len(before.Data) != len(after.Data) {
		return &core.Error{Code: core.Forbidden}
	}
	archived, ok := after.Data["archived"].(bool)
	if !ok {
		return &core.Error{Code: core.Forbidden}
	}
	toggle := before.Data.Bool("archived") != archived
	for key, old := range before.Data {
		value, exists := after.Data[key]
		if !exists {
			return &core.Error{Code: core.Forbidden}
		}
		if key == "archived" || reflect.DeepEqual(old, value) {
			continue
		}
		if toggle || archived || !setting(key) && key != "cover_photo_id" {
			return &core.Error{Code: core.Forbidden}
		}
	}
	if _, err := validate(after.Data); err != nil {
		return &core.Error{Code: core.Forbidden}
	}
	if err := references(v, after.Data); err != nil {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}
