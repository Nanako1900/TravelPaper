package members

import (
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestAddSelfReservesOrderAndDisambiguatesWithoutClaim(t *testing.T) {
	f := newBook()
	peer := companion(f, nil)
	f.Seed("invite", "", core.Data{"enabled": true, "_digest": "sample"})
	f.Engine.Register("join", changes.Policy{Join: true, HumanOnly: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
		m, err := AddSelf(ed)
		if err != nil {
			return changes.Result{}, err
		}
		if Voters(ed.View) != 2 || len(Ordered(ed.View, true)) != 3 {
			t.Fatal("unclaimed name counted as voter")
		}
		return changes.Result{Body: ed.Render(m)}, nil
	})
	user := &core.User{ID: core.NewID(), DisplayName: " 小禾 "}
	req := changes.Request{Actor: core.Actor{Via: core.Web, UserID: user.ID, Account: user}}
	got, err := f.Engine.Execute(t.Context(), req, changes.Command{Name: "join", Target: "sample"})
	d := core.Object(got.Body)
	order, _ := core.Int64(d["order"])
	color, _ := core.Int64(d["color"])
	if err != nil || d.String("name") != "小禾·2" || !d.Bool("claimed") || color != 2 || order != 3 || f.Image.Records[peer.Key].Data["_user_id"] != nil || f.Image.Groups[got.GroupID].MemberID != d.String("id") {
		t.Fatalf("join: %v %+v", err, d)
	}
}
