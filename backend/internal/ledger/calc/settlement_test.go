package calc

import (
	"slices"
	"testing"
)

func TestSuggestedPayerUsesActiveMembersPaidThenJoinOrder(t *testing.T) {
	members := []Member{{"d", 4, "active"}, {"b", 2, "active"}, {"a", 1, "active"}, {"c", 3, "left"}}
	balances := []Balance{
		{MemberID: "a", Paid: 40, Net: -50},
		{MemberID: "b", Paid: 20, Net: 10},
		{MemberID: "c", Paid: 0, Net: 0},
		{MemberID: "d", Paid: 20, Net: 40},
	}
	for _, tc := range []struct {
		name     string
		members  []Member
		balances []Balance
		want     string
	}{
		{"paid tie", members, balances, "b"},
		{"least paid", members[1:], balances, "b"},
		{"no payments", members, nil, "a"},
		{"missing balance is zero", members, balances[:3], "d"},
		{"one active", members[2:], balances, ""},
		{"none active", members[3:], balances, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := slices.Clone(tc.members)
			got := SuggestedPayer(tc.balances, tc.members)
			if got != tc.want || !slices.Equal(original, tc.members) {
				t.Errorf("got %q, want %q, members now %v", got, tc.want, tc.members)
			}
		})
	}
}

func TestSuggestTransfersReevaluatesLargestDebtsAndCreditsWithJoinOrderTies(t *testing.T) {
	for _, tc := range []struct {
		name string
		nets []Net
		want []Suggestion
	}{
		{"empty", nil, []Suggestion{}},
		{"settled", []Net{{"a", 0, 1}, {"b", 0, 2}}, []Suggestion{}},
		{"debt and credit ties",
			[]Net{{"a", -5, 4}, {"c", 5, 3}, {"b", -5, 2}, {"d", 5, 1}},
			[]Suggestion{{"b", "d", 5}, {"a", "c", 5}}},
		{"new largest debt after partial payment",
			[]Net{{"a", -9, 1}, {"b", -7, 2}, {"c", 8, 3}, {"d", 6, 4}, {"e", 2, 5}},
			[]Suggestion{{"a", "c", 8}, {"b", "d", 6}, {"a", "e", 1}, {"b", "e", 1}}},
		{"new largest credit after partial payment",
			[]Net{{"a", 9, 1}, {"b", 7, 2}, {"c", -8, 3}, {"d", -6, 4}, {"e", -2, 5}},
			[]Suggestion{{"c", "a", 8}, {"d", "b", 6}, {"e", "a", 1}, {"e", "b", 1}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := slices.Clone(tc.nets)
			got := SuggestTransfers(tc.nets)
			if got == nil || !slices.Equal(got, tc.want) || !slices.Equal(original, tc.nets) {
				t.Fatalf("got %v, want %v, nets now %v", got, tc.want, tc.nets)
			}
		})
	}
}
