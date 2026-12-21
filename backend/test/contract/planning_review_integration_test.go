//go:build integration

package contract_test

import (
	"reflect"
	"testing"
)

// The hotel connector supplies two images per option. A separate search
// tool, when available, supplies the three day and six highlight photos.
func reviewTrip(t *testing.T, book string, search bool) object {
	t.Helper()
	var ops []any
	for _, day := range []struct {
		date string
		refs []string
	}{
		{planDate, []string{"arrival", "garden1", "lunch1", "park1", "slot"}},
		{secondDay, []string{"breakfast2", "garden2", "lunch2", "park2", "dinner2"}},
		{lastDay, []string{"breakfast3", "garden3", "park3", "departure"}},
	} {
		date := day.date
		ops = append(ops, planOp("set_day", object{"date": date, "version": 0, "city": "雾川", "title": "示例之旅"}))
		var photos []any
		for _, ref := range day.refs {
			stop := reviewStop(t, date, ref)
			ops = append(ops, stop)
			if obj(t, stop["arguments"])["highlight"] == true {
				photos = append(photos, linkedPhoto("item", "$"+ref, ref))
			}
		}
		if date != planDate {
			ops = append(ops, planLeg(date, nil, "$"+day.refs[0]))
		}
		for i, next := range day.refs[1:] {
			ops = append(ops, planLeg(date, "$"+day.refs[i], "$"+next))
		}
		if date == secondDay {
			ops = append(ops, planLeg(date, "$dinner2", nil))
		}
		if search {
			ops = append(ops, linkedPhoto("day", date, date))
			ops = append(ops, photos...)
		}
	}
	for _, ref := range []string{"arrival", "departure"} {
		ops = append(ops, planOp("upsert_booking", object{"title": "Express", "item_id": "$" + ref}))
	}
	for _, ref := range []string{"a", "b", "c"} {
		ops = append(ops, linkedPhoto("candidate", "$"+ref, ref+"1"), linkedPhoto("candidate", "$"+ref, ref+"2"))
	}
	return object{"ops": ops, "book_id": book, "summary": "示例之旅"}
}

func reviewStop(t *testing.T, date, ref string) object {
	t.Helper()
	kind, title, at := "food", "Cafe", "08:00"
	switch ref {
	case "slot":
		stay := candidateSlot(lastDay)
		obj(t, stay["arguments"])["title"] = "Hotel"
		return stay
	case "arrival":
		kind, title = "transport", "Express"
	case "departure":
		kind, title, at = "transport", "Express", "18:00"
	case "garden1", "garden2", "garden3":
		kind, title, at = "sight", "Garden", "10:00"
	case "park1", "park2", "park3":
		kind, title, at = "sight", "Park", "14:00"
	case "breakfast2", "breakfast3":
	case "lunch1", "lunch2":
		at = "12:00"
	case "dinner2":
		at = "18:00"
	default:
		t.Fatalf("unknown stop %s", ref)
	}
	stop := planItem(date, ref, kind, title, object{"kind": "exact", "start": at})
	args := obj(t, stop["arguments"])
	if kind == "transport" {
		from, to := "星原", "雾川"
		if ref == "departure" {
			from, to = to, from
		}
		args["transport"] = object{"from": from, "to": to, "pax": 2, "service": "Express", "number": "E12"}
	}
	if kind == "sight" {
		args["highlight"] = true
	}
	return stop
}

func TestB7SDKThreeDayApprovalWithAndWithoutSightSearch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		search bool
		photos int32
		inputs int
	}{
		{"hotel and image search", true, 15, 48},
		{"hotel only", false, 6, 39},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := visit(t)
			v.call(t, v.owner, "patchBook", v.book, `{"end_date":"2026-12-03"}`, 200, "If-Match", `"1"`)
			seen := tripPhotoSource(t, v)
			trip := reviewTrip(t, v.book, tc.search)
			if ops, ok := trip["ops"].([]any); !ok || len(ops) != tc.inputs {
				t.Fatal("unexpected batch size")
			}
			id := v.held(t, "apply_changes", trip)
			rowsOf(t, v.tool(t, "get_day", object{"book_id": v.book, "date": planDate}, ""), "items", 0)
			approved := v.call(t, v.owner, "confirmChangeSet", v.book+"/"+id, "", 200)
			// Linking the two bookings also updates their parent items.
			wantFields(t, approved.body, object{"status": "applied", "op_count": tc.inputs + 2})
			if seen.Load() != tc.photos {
				t.Fatalf("got %d downloads, want %d", seen.Load(), tc.photos)
			}
			book := object{"book_id": v.book}
			result := v.tool(t, "check_book", book, "")
			if !reflect.DeepEqual(result, v.call(t, v.peer, "getCompleteness", v.book, "", 200).body) {
				t.Fatal("SDK and REST reports differ")
			}
			rowsOf(t, v.tool(t, "list_bookings", book, ""), "items", 2)
			issues := 0
			for i, day := range rowsOf(t, result, "days", 3) {
				q := object{"book_id": v.book, "date": day["date"]}
				d := v.tool(t, "get_day", q, "")
				rowsOf(t, d, "legs", []int{4, 6, 4}[i])
				want := []any{}
				if !tc.search {
					want = append(want, object{"code": "missing_day_photo"})
				}
				for _, item := range rowsOf(t, d, "items", []int{5, 5, 4}[i]) {
					if item["type"] == "stay" {
						wantFields(t, item, object{"undecided": true, "chosen_candidate_id": nil})
						for _, c := range rowsOf(t, item, "candidates", 3) {
							if photos, ok := c["photo_ids"].([]any); !ok || len(photos) != 2 || photos[0] == photos[1] {
								t.Fatal("expected two distinct photos per option")
							}
						}
						want = append(want, object{"code": "undecided_item", "item_id": item["id"], "decide_by": "2026-11-30"})
					}
					if !tc.search && item["type"] == "sight" {
						want = append(want, object{"code": "missing_item_photo", "item_id": item["id"]})
					}
				}
				if !reflect.DeepEqual(want, day["issues"]) {
					t.Fatalf("day %d: expected %v, got %v", i+1, want, day["issues"])
				}
				if !reflect.DeepEqual(day, rowsOf(t, v.tool(t, "check_book", q, ""), "days", 1)[0]) {
					t.Fatal("single day and full trip checks differ")
				}
				issues += len(want)
			}
			wantFields(t, result, object{"issue_count": issues})
			t.Logf("one batch of %d inputs held, then approved. 14 stops, 14 legs, 2 rail bookings, %d local HTTPS downloads, 3 stay options. SDK = REST, issue_count=%d.", tc.inputs, tc.photos, issues)
			v.cleanLogs(t)
		})
	}
}
