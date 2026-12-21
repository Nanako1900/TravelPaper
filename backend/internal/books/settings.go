package books

import (
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // Keep IANA zones available in images without a zoneinfo directory.

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

var settings = []string{"title", "start_date", "end_date", "timezone", "local_currency", "settle_currency"}

var editable = append(slices.Clone(settings), "cover_photo_id")
var creation = append(slices.Clone(settings), "member_names")

var zoneName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*(/[A-Za-z0-9_+.-]+)*$`)

// ValidateSettings checks the required metadata shared by all book readers.
func ValidateSettings(data core.Data) (*time.Location, error) {
	if !fields.Text(data["title"], 80) {
		return nil, core.Invalid("title")
	}
	if _, _, err := fields.BookDates(data); err != nil {
		return nil, err
	}
	zone := data.String("timezone")
	if len(zone) > 64 || !zoneName.MatchString(zone) || strings.Contains(zone, "/.") || zone == "Local" || zone == "localtime" ||
		zone == "posixrules" || strings.HasPrefix(zone, "right/") || strings.HasPrefix(zone, "posix/") {
		return nil, core.Invalid("timezone")
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, core.Invalid("timezone")
	}
	for _, key := range []string{"local_currency", "settle_currency"} {
		if !fields.Currency(data.String(key)) {
			return nil, core.Invalid(key)
		}
	}
	return loc, nil
}

func patch(v *changes.View, data, input core.Data) error {
	if len(input) == 0 || !fields.Only(input, editable...) {
		return core.Invalid("body")
	}
	maps.Copy(data, input)
	if _, err := ValidateSettings(data); err != nil {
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
	for _, kind := range []string{"attachment", "item", "leg", "journal", "page", "day"} {
		for _, row := range v.List(kind) {
			if outsideRow(row, outside) {
				return core.Rule("date_outside_book")
			}
		}
	}
	return nil
}

func outsideRow(row core.Record, outside func(string) bool) bool {
	d := row.Data
	switch row.Kind {
	case "attachment":
		target := core.Object(d["target"])
		return target.String("type") == "day" && outside(target.String("id"))
	case "item":
		return itemOutsideBook(d, outside)
	case "leg":
		return outside(d.String("date"))
	case "journal":
		return d.String("date") != "" && outside(d.String("date"))
	case "page":
		return d.String("pinned_date") != "" && outside(d.String("pinned_date"))
	case "day":
		// Undo can leave an empty day with a nonzero version.
		return outside(row.ID) && (d["city"] != nil || d["title"] != nil || d["photo_id"] != nil)
	}
	return false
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
		if toggle || archived || !slices.Contains(editable, key) {
			return &core.Error{Code: core.Forbidden}
		}
	}
	if _, err := ValidateSettings(after.Data); err != nil || references(v, after.Data) != nil {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}
