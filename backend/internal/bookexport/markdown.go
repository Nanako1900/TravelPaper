package bookexport

import (
	"bytes"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

// Markdown is a reading copy. Only generated structure and checked HTTP(S)
// destinations are active. The archive preserves the original source text.
func Markdown(v *changes.View) ([]byte, error) {
	if err := authorize(v); err != nil {
		return nil, err
	}
	calendar, err := days.List(v)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	b := v.Book().Data
	heading(&out, "# ", inline(b.String("title")))
	authors := map[string]string{}
	var names []string
	for _, r := range members.Ordered(v, false) {
		authors[r.ID] = inline(r.Data.String("name"))
		if r.Data.String("status") == "active" {
			names = append(names, authors[r.ID])
		}
	}
	heading(&out, "", b.String("start_date")+" — "+b.String("end_date"), strings.Join(names, " · "))
	items, legs := byDate(v, "item", "date"), byDate(v, "leg", "date")
	pages, journals := byDate(v, "page", "pinned_date"), byDate(v, "journal", "date")
	for _, day := range calendar {
		date := day.String("date")
		heading(&out, "## ", date, inline(day.String("title")), inline(day.String("city")))
		timeline(&out, items[date], legs[date], authors)
		writePages(&out, "### ", pages[date])
		for _, j := range journals[date] {
			heading(&out, "### ", authors[j.String("member_id")])
			body(&out, j.String("body_md"))
		}
	}
	writePages(&out, "## ", pages[""])
	return out.Bytes(), nil
}

func byDate(v *changes.View, kind, field string) map[string][]core.Data {
	out := make(map[string][]core.Data)
	for _, r := range ordered(v, kind) {
		date := r.Data.String(field)
		r.Data["id"] = r.ID
		out[date] = append(out[date], r.Data)
	}
	return out
}

func writePages(out *bytes.Buffer, level string, pages []core.Data) {
	for _, p := range pages {
		heading(out, level, inline(p.String("title")))
		body(out, p.String("body_md"))
	}
}

func heading(out *bytes.Buffer, prefix string, parts ...string) {
	out.WriteString(prefix)
	out.WriteString(join(parts...))
	out.WriteString("\n\n")
}

func join(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

// Put each route immediately after its origin. A missing origin is the
// outward leg from the overnight stay, before the day's first item.
func timeline(out *bytes.Buffer, items, legs []core.Data, names map[string]string) {
	routes := make(map[string]core.Data)
	for _, leg := range legs {
		routes[leg.String("from_item_id")] = leg
	}
	writeLeg(out, routes[""])
	for _, item := range items {
		time := core.Object(item["time"])
		when := inline(time.String("label"))
		start, end := time.String("start"), time.String("end")
		if fields.Clock(start) {
			when = start
			if fields.Clock(end) {
				when += "–" + end
			}
		}
		label := inline(item.String("title"))
		if when != "" {
			label = when + "  " + label
		}
		place := core.Object(item["place"])
		who := []string{}
		ids, _ := item["participant_ids"].([]any)
		for _, value := range ids {
			id, _ := value.(string)
			who = append(who, names[id])
		}
		out.WriteString("- " + join(label, inline(place.String("name")), inline(place.String("address")), join(who...), inline(item.String("note"))) + "\n")
		writeDetails(out, item)
		links, _ := item["links"].([]any)
		for _, value := range links {
			link := core.Object(value)
			if url := link.String("url"); fields.URL(url) {
				out.WriteString("  - [" + inline(link.String("label")) + "](" + urlEscapes.Replace(url) + ")\n")
			}
		}
		writeLeg(out, routes[item.String("id")])
	}
	if len(items) != 0 {
		out.WriteByte('\n')
	}
}

// A long-distance trip can cross midnight and a stay can cover several
// days. Their clocks are independent of the itinerary's optional time.
func writeDetails(out *bytes.Buffer, item core.Data) {
	if route := core.Object(item["transport"]); route != nil {
		from := timed(route.String("from"), route.String("depart_time"))
		to := timed(route.String("to"), route.String("arrive_time"))
		out.WriteString("  - " + join(inline(route.String("service")), inline(route.String("number")), from+" → "+to) + "\n")
	}
	if stay := core.Object(item["stay"]); stay != nil {
		in := timed(stay.String("check_in_date"), stay.String("check_in_time"))
		until := timed(stay.String("check_out_date"), stay.String("check_out_time"))
		out.WriteString("  - " + join(in+" → "+until, inline(stay.String("room"))) + "\n")
	}
}

func timed(text, clock string) string {
	if fields.Clock(clock) {
		return inline(text) + " " + clock
	}
	return inline(text)
}

// Only the reading copy uses these labels. Structured exports keep LegMode.
var legModeLabels = map[string]string{
	"walk":            "步行",
	"metro":           "地铁",
	"train":           "火车",
	"high_speed_rail": "高铁",
	"tram":            "有轨电车",
	"car":             "汽车",
	"ferry":           "渡轮",
	"flight":          "飞机",
	"bike":            "骑行",
	"bus":             "巴士",
	"taxi":            "出租车",
	"other":           "其他",
}

func writeLeg(out *bytes.Buffer, leg core.Data) {
	if leg == nil {
		return
	}
	mode := legModeLabels[schedule.LegMode(leg.String("mode"))]
	if mode == "" {
		mode = legModeLabels["other"]
	}
	var duration string
	if minutes, ok := core.Int64(leg["minutes"]); ok {
		duration = strconv.FormatInt(minutes, 10) + " 分钟"
	}
	out.WriteString("- → " + join(mode, inline(leg.String("line")), duration, inline(leg.String("note"))) + "\n")
}

// Escape syntax before concatenating fields. In particular a closing bracket,
// a backslash or an entity from a label cannot end a generated link. Bare
// schemes in prose are text. User-authored HTML, images and links are inert.
var textEscapes = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", "\\", "&#92;", "`", "&#96;",
	"[", "&#91;", "]", "&#93;", "#", "&#35;", ":", "&#58;", "~", "&#126;",
)

var urlEscapes = strings.NewReplacer(
	"(", "%28", ")", "%29", "<", "%3C", ">", "%3E", "&", "&amp;", "\"", "%22", "'", "%27",
)

func inline(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, s)
	return textEscapes.Replace(strings.TrimSpace(s))
}

func body(out *bytes.Buffer, text string) {
	if text == "" {
		return
	}
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for {
		line, rest, more := strings.Cut(text, "\n")
		s := inline(line)
		if s != "" {
			// Preserve prose line breaks and simple lists, emphasis and tables.
			// Setext underlines must not introduce an extra book section.
			if strings.Trim(s, "=-") == "" {
				s = "\\" + s
			}
			out.WriteString(s)
			if more && rest != "" && rest[0] != '\n' {
				out.WriteString("  ")
			}
		}
		out.WriteByte('\n')
		if !more {
			break
		}
		text = rest
	}
	out.WriteByte('\n')
}
