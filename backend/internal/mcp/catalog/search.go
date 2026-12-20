package catalog

import (
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Only these publicly projected text fields participate in matching. Never
// search serialized records, URLs, account bindings or arbitrary metadata.
var searchable = []struct {
	kind  string
	paths []string
}{
	{"book", []string{"title"}},
	{"member", []string{"name"}},
	{"day", []string{"title", "city"}},
	{"item", []string{
		"title", "note", "place.name", "place.address", "time.label", "links.label",
		"transport.from", "transport.to", "transport.service", "transport.number", "transport.seat_class",
		"transport.reservation_no", "transport.seats", "transport.pickup", "stay.room", "stay.confirmation_no",
	}},
	{"leg", []string{"note"}},
	{"booking", []string{"title", "note", "confirmation_no"}},
	{"expense", []string{"description", "tax_refund.store", "tax_refund.refund_method"}},
	{"page", []string{"title", "body_md"}},
	{"journal", []string{"body_md"}},
}

func search(v *changes.View, args core.Data) (core.Data, error) {
	if !fields.Text(args["query"], 200) {
		return nil, core.Invalid("query")
	}
	q := strings.ToLower(strings.TrimSpace(args.String("query")))
	rows := []core.Data{}
	for _, group := range searchable {
		for _, r := range v.List(group.kind) {
			d := v.Render(r)
			for _, path := range group.paths {
				if excerpt := match(d, path, q); excerpt != "" {
					row := core.Data{"entity": r.Kind, "entity_id": d["id"], "date": d["date"], "version": d["version"], "field": path, "excerpt": excerpt}
					rows = append(rows, row)
					break
				}
			}
		}
	}
	return page(rows, args)
}

func match(d core.Data, path, q string) string {
	key, child, nested := strings.Cut(path, ".")
	if !nested {
		return excerpt(d.String(key), q)
	}
	if entries, ok := d[key].([]any); ok {
		for _, item := range entries {
			if found := excerpt(core.Object(item).String(child), q); found != "" {
				return found
			}
		}
		return ""
	}
	return excerpt(core.Object(d[key]).String(child), q)
}

// Index into the original text by character. A change of case can change
// the byte length of a character, and a match can follow multibyte text.
func excerpt(s, q string) string {
	lower := strings.ToLower(s)
	pos := strings.Index(lower, q)
	if pos < 0 {
		return ""
	}
	start := utf8.RuneCountInString(lower[:pos])
	chars := []rune(s)
	return string(chars[max(0, start-40):min(len(chars), start+utf8.RuneCountInString(q)+40)])
}
