package contract_test

import (
	"slices"
	"strings"
	"testing"
)

// These are the response projections from data-model.md. A missing required
// key is different from a key whose value may be null, including in lists.
func TestRequiredResponseFields(t *testing.T) {
	const (
		versioned = "id book_id version created_at updated_at updated_by_member_id "
		book      = versioned + "title start_date end_date timezone local_currency settle_currency cover_photo_id photo_ids? archived phase baseline me pending_deletion"
		day       = "date version updated_by_member_id city title photo_id photo_ids? stay_item_id drift"
		changes   = "id book_id created_at actor summary status op_count pre_snapshot_id ops"
	)
	d := load(t)
	models := obj(t, obj(t, d.root["components"])["schemas"])
	for name, fields := range map[string]string{
		"User": "id display_name avatar_url", "Me": "id display_name avatar_url csrf_token",
		"Book": book, "BookListEntry": book + " members deleted_at", "BookOverview": "book members days counts",
		"BookCounts": "inbox bookings_todo bookings_total", "MemberCard": "id name color claimed avatar_url",
		"PendingApproval": "requested_by_member_id requested_at",
		"Member":          versioned + "name claimed status color avatar_url order pending_removal",
		"Day":             day, "DaySummary": day + " stay_title item_count", "DayDetail": "day items legs checks",
		"DayCheck": "kind item_id minutes", "AttentionTarget": "book_id type id",
		"Attention":          "kind target subject date actor_member_id count? assignee_member_id? overdue?",
		"Baseline":           "snapshot_id set_at set_by_member_id changes_since ai_changes_since highlights",
		"BaselineHighlight":  "change_set_id actor summary op_count",
		"InviteCover":        "title start_date end_date invited_by members unclaimed my_book_id",
		"AcceptInviteResult": "book_id member_id", "UnclaimedMember": "id name color",
		"Item": versioned + "date sort time title type note links place estimate estimate_per_person " +
			"participant_ids needs_booking highlight transport stay cover_photo_id photo_ids? booking_id attachment_ids candidates? chosen_candidate_id? undecided? decide_by?",
		"Candidate":        "id name place estimate estimate_per_person links note stay transport photo_ids",
		"BookCompleteness": "days issue_count",
		"Transport":        "from to service number depart_time arrive_time seat_class pax fare booking_rule reservation_no seats pickup",
		"Stay":             "check_in_date check_out_date check_in_time check_out_time room guests confirmation_no",
		"Leg":              versioned + "date from_item_id to_item_id mode line? minutes cost cost_per_person note maps_url",
		"Booking":          versioned + "title item_id assignee_member_id due_date status paid free_cancel_until confirmation_no note expense_id attachment_ids?",
		"Attachment":       versioned + "role mime size filename taken_at uploaded_by_member_id visibility target photo urls",
		"ChangeSet":        changes + " skipped?", "ChangeSetListEntry": changes, "Actor": "member_id via ai_connection_id client_name",
		"ChangeOp": "id entity entity_id date? action title fields reverted", "FieldChange": "name before after",
		"HeldResult": "change_set_id status", "TrashEntry": "entity id entity_id title deleted_at expires_at deleted_by_member_id",
		"Money": "amount currency", "MoneyRange": "min max currency",
		"BalanceSummary": "balances my_net my_spent pending_refunds refund_summary suggested_payer_member_id settled",
		"Settlement":     "transfers settled", "RateTable": "settle_currency rates missing",
		"Budget": "total by_day by_category by_member", "TaxRefundOverview": "totals groups departure_date rules refund_summary",
		"RefundSummary": "shared mine", "RefundAmounts": "in_transit below_threshold missing_rate_count unknown_threshold_count",
	} {
		t.Run(name, func(t *testing.T) {
			checkFields(t, d, obj(t, models[name]), strings.Fields(fields))
		})
	}
}

func TestRestoreUsesDeletionIDAndReturnsOriginalEntity(t *testing.T) {
	d := load(t)
	list := obj(t, operation(t, d, "/trash", "get")["responses"])
	items, ok := d.example(t, list["200"], "default")["items"].([]any)
	if !ok || len(items) == 0 {
		t.Fatal("expected a deleted item in the trash example")
	}
	entry := obj(t, items[0])
	param := obj(t, obj(t, obj(t, d.root["components"])["parameters"])["TrashID"])
	if param["name"] != "trash_id" || param["example"] != entry["id"] || entry["id"] == entry["entity_id"] {
		t.Fatal("trash_id must identify the deletion separately from the original entity")
	}
	restore := obj(t, operation(t, d, "/trash/{trash_id}/restore", "post")["responses"])
	if d.example(t, restore["200"], "default")["id"] != entry["entity_id"] {
		t.Fatal("restore must return the original entity ID")
	}
}

func checkFields(t *testing.T, d document, model object, want []string) {
	t.Helper()
	var names, required []string
	parts, ok := model["allOf"].([]any)
	if !ok {
		parts = []any{model}
	}
	for _, raw := range parts {
		part, ref := d.resolve(t, obj(t, raw), "")
		for key, field := range obj(t, part["properties"]) {
			names = append(names, key)
			serverField := ref == schemas+"Versioned" || key == "pending_deletion" || key == "pending_removal" || key == "deleted_at"
			if serverField && obj(t, field)["readOnly"] != true {
				t.Errorf("server field %s must be read-only", key)
			}
		}
		keys, ok := part["required"].([]any)
		if !ok {
			t.Fatalf("missing required list in %s", ref)
		}
		for _, field := range keys {
			key, ok := field.(string)
			if !ok {
				t.Fatalf("invalid required field: %v", field)
			}
			required = append(required, key)
		}
	}
	var mandatory []string
	for i, field := range want {
		if key, conditional := strings.CutSuffix(field, "?"); conditional {
			want[i] = key // ChangeOp.date is required only for day operations.
		} else {
			mandatory = append(mandatory, field)
		}
	}
	slices.Sort(want)
	slices.Sort(names)
	if !slices.Equal(want, names) {
		t.Errorf("properties = %v, want %v", names, want)
	}
	slices.Sort(mandatory)
	slices.Sort(required)
	if !slices.Equal(mandatory, required) {
		t.Errorf("required = %v, want %v", required, mandatory)
	}
}
