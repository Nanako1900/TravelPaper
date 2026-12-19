package calc

import (
	"maps"
	"slices"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestAllocateByWeightWithOrderedRemainders(t *testing.T) {
	for _, tc := range []struct {
		total         int64
		weights, want []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{101, []int64{1, 1, 1}, []int64{34, 34, 33}},
		{4, []int64{2, 1, 1}, []int64{2, 1, 1}},
		{5, []int64{2, 1, 1}, []int64{3, 1, 1}},
		{-100, []int64{1, 1, 1}, []int64{-34, -33, -33}},
		{2, []int64{0, 1, -2, 1, 7}, []int64{0, 1, 0, 0, 1}},
		{0, []int64{1, 2}, []int64{0, 0}},
		{3, []int64{-1, 0}, []int64{0, 0}},
		{3, nil, []int64{}},
		{fields.MaxAmount, []int64{fields.MaxAmount, fields.MaxAmount}, []int64{4503599627370496, 4503599627370495}},
	} {
		weights := slices.Clone(tc.weights)
		got := Allocate(tc.total, weights)
		if got == nil || !slices.Equal(got, tc.want) || !slices.Equal(weights, tc.weights) {
			t.Errorf("Allocate(%d, %v) = %v, want %v, weights now %v", tc.total, tc.weights, got, tc.want, weights)
		}
	}
}

func TestOwedSharesAllModesUseJoinOrder(t *testing.T) {
	members := []Member{{"b", 3, "active"}, {"a", 2, "active"}, {"c", 1, "left"}}
	everyone := []string{"b", "a"}
	parts := []Part{{MemberID: "a"}, {MemberID: "b"}, {MemberID: "c"}}
	for _, tc := range []struct {
		split Split
		want  map[string]int64
	}{
		{Split{"equal", nil}, map[string]int64{"a": 4, "b": 3}},
		{Split{"equal", parts}, map[string]int64{"c": 3, "a": 2, "b": 2}},
		{Split{"subset", parts[1:]}, map[string]int64{"c": 4, "b": 3}},
		{Split{"shares", []Part{{MemberID: "a", Shares: 3}, {MemberID: "b", Shares: 1}}}, map[string]int64{"a": 6, "b": 1}},
		{Split{"exact", []Part{{MemberID: "a", Amount: 40}, {MemberID: "c", Amount: 60}}}, map[string]int64{"a": 2, "c": 5}},
		{Split{"personal", nil}, map[string]int64{"b": 7}},
	} {
		e := Expense{Payers: []Payer{{"b", 100}}, Split: tc.split}
		got := OwedShares(e, 7, members, everyone)
		if !maps.Equal(got, tc.want) {
			t.Errorf("split %+v: got %v, want %v", tc.split, got, tc.want)
		}
	}
}

func TestPaidSharesRemainderFollowsJoinOrderEvenOnRefunds(t *testing.T) {
	members := []Member{{"a", 2, "active"}, {"b", 1, "active"}}
	e := Expense{Payers: []Payer{{"a", 7000}, {"b", 3000}}}
	for _, sign := range []int64{1, -1} {
		got := PaidShares(e, sign*11, members)
		want := map[string]int64{"b": sign * 4, "a": sign * 7}
		if !maps.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestTiedAndUnknownMembersGetDeterministicRemainders(t *testing.T) {
	members := []Member{{"d", 1, "active"}, {"c", 1, "active"}}
	e := Expense{Split: Split{Mode: "equal"}}
	for _, tc := range []struct {
		total int64
		want  map[string]int64
	}{
		{1, map[string]int64{"c": 1, "d": 0, "a": 0, "b": 0}},
		{3, map[string]int64{"c": 1, "d": 1, "a": 1, "b": 0}},
	} {
		got := OwedShares(e, tc.total, members, []string{"a", "b", "c", "d"})
		if !maps.Equal(got, tc.want) {
			t.Fatalf("got %v, want %v", got, tc.want)
		}
	}
}
