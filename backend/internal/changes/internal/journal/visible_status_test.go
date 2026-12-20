package journal

import "testing"

func TestMixedGroupStatusAndFilterReflectVisibleReversalsOnly(t *testing.T) {
	v := newView()
	private := operation(v, 2)
	private.After.PrivateTo = id(4)
	public := operation(v, 1)
	g := addGroup(v, 1, public, private)
	g.Status = "partially_reverted"
	for _, tc := range []struct{ op, want string }{{private.ID, "applied"}, {public.ID, "reverted"}} {
		v.Image.Reversed = map[string]string{tc.op: id(9)}
		if got := detail(t, v, g.ID); got["status"] != tc.want || got["op_count"] != 1 {
			t.Fatalf("private reversal leaked in detail: %v", got)
		}
		v.Status = tc.want
		page := list(t, v.List, "", 20)
		checkPage(t, page, nil, g.ID)
		if dataSlice(t, page, "items")[0]["status"] != tc.want {
			t.Fatal("private reversal leaked in list")
		}
		v.Status = "partially_reverted"
		checkPage(t, list(t, v.List, "", 20), nil)
		owner := v
		owner.Actor.UserID = id(4)
		checkPage(t, list(t, owner.List, "", 20), nil, g.ID)
	}
}
