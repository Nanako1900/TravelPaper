package bookexport_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookexport"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (f *trip) markdown(t *testing.T) string {
	t.Helper()
	var data []byte
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		var err error
		data, err = bookexport.Markdown(v)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (f *trip) itinerary(t *testing.T) {
	t.Helper()
	f.run(t, f.Request(), changes.Command{Name: "patchDay", Target: first, Version: number(0), Input: core.Data{"city": "雾川", "title": "星原"}})
	b := f.create(t, "createItem", core.Data{"date": first, "title": "星原", "time": core.Data{"kind": "exact", "start": "14:30"}})
	a := f.create(t, "createItem", core.Data{"date": first, "title": "雾川", "time": core.Data{"kind": "range", "start": "09:00", "end": "10:00"},
		"place": core.Data{"name": "星原", "address": "雾川"}, "participant_ids": []string{f.peer.Actor.MemberID}, "note": "团团"})
	// A time-only edit must not undo the manually maintained order.
	f.run(t, f.Request(), changes.Command{Name: "patchItem", Target: b, Version: number(1), Input: core.Data{"time": core.Data{"start": "08:00"}}})
	f.create(t, "upsertLeg", core.Data{"date": first, "from_item_id": b, "to_item_id": nil, "mode": "taxi"})
	f.create(t, "upsertLeg", core.Data{"date": first, "from_item_id": a, "to_item_id": b, "mode": "bus", "minutes": 15, "note": "雾川"})
	f.create(t, "upsertLeg", core.Data{"date": first, "from_item_id": nil, "to_item_id": a, "mode": "walk", "minutes": 5})
}

func TestMarkdownReadingOrderEmptyDaysAndAllAuthors(t *testing.T) {
	f := example()
	f.itinerary(t)
	page := func(order, title, body string, date any) string {
		return f.create(t, "createPage", core.Data{"title": title, "sort": order, "body_md": body, "pinned_date": date})
	}
	page("b", "星原", "**星原**", first)
	page("a", "雾川", "雾川\r\n星原", first)
	page("c", "示例之旅", "团团", nil)
	deleted := page("d", "团团", "星原", nil)
	f.run(t, f.Request(), changes.Command{Name: "deletePage", Target: deleted, Version: number(1)})
	for _, req := range []changes.Request{f.peer, f.Request()} {
		f.run(t, req, changes.Command{Name: "writeJournal", Target: first, Input: core.Data{"body_md": "**示例之旅**"}})
	}
	f.run(t, f.peer, changes.Command{Name: "writeJournal", Target: last, Input: core.Data{"body_md": "**雾川**"}})
	text := f.markdown(t)
	want := []string{"# 示例之旅", first + " — " + last + " · 阿树 · 小禾", "## " + first + " · 星原 · 雾川",
		"- → 步行 · 5 分钟\n", "- 09:00–10:00  雾川 · 星原 · 雾川 · 小禾 · 团团", "- → 巴士 · 15 分钟 · 雾川\n", "- 08:00  星原", "- → 出租车\n",
		"### 雾川\n\n雾川  \n星原", "### 星原\n\n**星原**", "### 阿树\n\n**示例之旅**", "### 小禾\n\n**示例之旅**",
		"## " + last + "\n", "### 小禾\n\n**雾川**", "## 示例之旅\n\n团团"}
	rest := text
	for _, part := range want {
		_, after, found := strings.Cut(rest, part)
		if !found {
			t.Fatalf("missing or misplaced %q in\n%s", part, text)
		}
		rest = after
	}
	if !strings.HasPrefix(text, "# 示例之旅\n") || strings.Contains(text, "## 团团") || strings.Count(text, "**星原**") != 1 {
		t.Fatalf("deleted, duplicated or missing page in\n%s", text)
	}
}

func TestMarkdownLegLabelsAndDurationsPreserveStructuredData(t *testing.T) {
	for _, tc := range []struct {
		mode    string
		minutes *int64
		note    string
		want    string
	}{
		{"walk", number(0), "", "步行 · 0 分钟"},
		{"metro", number(20), "", "地铁 · 20 分钟"},
		{"train", nil, "", "火车"},
		{"high_speed_rail", number(1440), "", "高铁 · 1440 分钟"},
		{"bus", number(1), "星原", "巴士 · 1 分钟 · 星原"},
		{"tram", nil, "", "有轨电车"},
		{"car", nil, "", "汽车"},
		{"ferry", nil, "", "渡轮"},
		{"flight", nil, "", "飞机"},
		{"bike", nil, "", "骑行"},
		{"taxi", number(10), "", "出租车 · 10 分钟"},
		{"other", nil, "subway · 20 min\n[雾川]<星原>", "其他 · subway · 20 min &#91;雾川&#93;&lt;星原&gt;"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			f := example()
			item := f.create(t, "createItem", core.Data{"date": first, "title": "雾川"})
			input := core.Data{"date": first, "from_item_id": nil, "to_item_id": item, "mode": tc.mode}
			if tc.minutes != nil {
				input["minutes"] = *tc.minutes
			}
			if tc.note != "" {
				input["note"] = tc.note
			}
			result := f.run(t, f.Request(), changes.Command{Name: "upsertLeg", Input: input})
			text := f.markdown(t)
			if !strings.Contains(text, "\n- → "+tc.want+"\n- 雾川\n") || strings.Count(text, "- → ") != 1 {
				t.Errorf("want a single leg %q before 雾川 in\n%s", tc.want, text)
			}
			doc := decode(t, f.export(t, f.Request())["book.json"])
			for _, leg := range []core.Data{core.Object(result.Body), find(t, doc, "legs", id(result))} {
				same(t, leg["mode"], tc.mode)
				same(t, leg["minutes"], tc.minutes)
				same(t, leg["note"], input["note"])
			}
		})
	}
}

func TestMarkdownOnlyActivatesTrustedStructureAndHTTPLinks(t *testing.T) {
	f := example()
	input := "<script>星原</script>\r\n# 雾川\r![星原](javascript:1)\n[雾川]: data:text/html\n\\[星原](file:1)\n&amp;\n```\n==="
	f.run(t, f.Request(), changes.Command{Name: "patchBook", Target: f.BookID, Version: number(1), Input: core.Data{"title": "示例之旅\n# 星原"}})
	f.create(t, "createItem", core.Data{"date": first, "title": "星原\r## 雾川", "note": "<img src=x>",
		"links": []core.Data{{"label": "星原](javascript:1)", "url": "https://example.invalid/a(b)?a=1&b=2"}}})
	f.create(t, "createPage", core.Data{"title": "<b>星原</b>", "body_md": input})
	f.run(t, f.peer, changes.Command{Name: "writeJournal", Target: last, Input: core.Data{"body_md": input}})
	text := f.markdown(t)
	for _, forbidden := range []string{"<", ">", "\r", "\n# 星原", "\n# 雾川", "\n## 雾川", "javascript:", "data:", "file:", "![", "\n===", "```"} {
		if strings.Contains(text, forbidden) {
			t.Errorf("unsafe %q in\n%s", forbidden, text)
		}
	}
	if strings.Count(text, "&lt;script&gt;星原&lt;/script&gt;") != 2 || strings.Count(text, "](") != 1 ||
		!strings.Contains(text, "](https://example.invalid/a%28b%29?a=1&amp;b=2)") || !strings.Contains(text, "&amp;amp;") {
		t.Fatalf("lost literal text or safe link in\n%s", text)
	}
	doc := decode(t, f.export(t, f.Request())["book.json"])
	same(t, rows(t, doc, "pages")[0]["body_md"], input)
	same(t, rows(t, doc, "journals")[0]["body_md"], input)
}

func TestMarkdownRefusesCorruptCalendar(t *testing.T) {
	f := example()
	f.Image.Records[core.Key{Kind: "book", ID: f.BookID}].Data["end_date"] = "2026-12-29"
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		out, err := bookexport.Markdown(v)
		if out != nil {
			t.Fatal("partial book returned")
		}
		return err
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected invalid calendar, got %v", err)
	}
}

func TestMarkdownItineraryIncludesTravelAndStayTimes(t *testing.T) {
	f := example()
	f.create(t, "createItem", core.Data{"title": "示例之旅", "date": first, "type": "transport",
		"time":      core.Data{"kind": "period", "label": "雾川"},
		"transport": core.Data{"from": "雾川", "to": "星原", "service": "团团", "pax": 2, "depart_time": "23:10", "arrive_time": "00:30"}})
	f.create(t, "createItem", core.Data{"title": "星原", "date": first, "type": "stay",
		"stay": core.Data{"check_in_date": first, "check_out_date": last, "check_out_time": "10:00"}})
	text := f.markdown(t)
	for _, part := range []string{"- 雾川  示例之旅", "  - 团团 · 雾川 23:10 → 星原 00:30", "  - " + first + " → " + last + " 10:00"} {
		if !strings.Contains(text, part) {
			t.Errorf("missing %q in\n%s", part, text)
		}
	}
}

func TestMarkdownSkipsUnsafeStoredLinkAndPrivateData(t *testing.T) {
	f := example()
	key := f.create(t, "createItem", core.Data{"title": "雾川", "date": first,
		"links": []core.Data{{"label": "星原", "url": "https://example.invalid/"}}})
	if !strings.Contains(f.markdown(t), "[星原](https://example.invalid/)") {
		t.Fatal("missing allowed link")
	}
	personal(t, f, f.peer, "团团")
	f.upload(t, f.peer, nil, false, "星原")
	row := f.Image.Records[core.Key{Kind: "item", ID: key}]
	links, ok := row.Data["links"].([]any)
	if !ok || len(links) != 1 {
		t.Fatal("missing link fixture")
	}
	core.Object(links[0])["url"] = "javascript:1"
	text := f.markdown(t)
	for _, hidden := range []string{"javascript", "团团", "雾川.jpg", "星原"} {
		if strings.Contains(text, hidden) {
			t.Errorf("unexpected %q in reading copy", hidden)
		}
	}
}

func TestMarkdownDoesNotEmitAnUnknownStoredLegMode(t *testing.T) {
	f := example()
	item := f.create(t, "createItem", core.Data{"date": first, "title": "雾川"})
	leg := f.create(t, "upsertLeg", core.Data{"date": first, "from_item_id": nil, "to_item_id": item, "mode": "walk"})
	row := f.Image.Records[core.Key{Kind: "leg", ID: leg}]
	row.Data["mode"] = "<星原>"
	text := f.markdown(t)
	if !strings.Contains(text, "\n- → 其他\n") || strings.Contains(text, "星原") {
		t.Errorf("expected fallback for an unknown mode, got %q", text)
	}
}

func TestMarkdownReadsLegacyModesAndEscapesLineBeforeDuration(t *testing.T) {
	for old, label := range map[string]string{"subway": "地铁", "jr": "火车", "shinkansen": "高铁"} {
		t.Run(old, func(t *testing.T) {
			f := example()
			item := f.create(t, "createItem", core.Data{"date": first, "title": "雾川"})
			f.Seed("leg", "", core.Data{"date": first, "from_item_id": nil, "to_item_id": item,
				"mode": old, "line": "[星原]<雾川>", "minutes": 20, "note": "示例之旅"})
			if !strings.Contains(f.markdown(t), "\n- → "+label+" · &#91;星原&#93;&lt;雾川&gt; · 20 分钟 · 示例之旅\n") {
				t.Fatal("legacy mode, escaped line or duration missing")
			}
		})
	}
}
