package members

import (
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestAddSelfValidatesTheFullDisplayNameBeforeTruncatingAndDisambiguating(t *testing.T) {
	long := strings.Repeat("团", 21)
	for _, tc := range []struct {
		label, display, reserved, want string
	}{
		{"empty", " \u3000 ", "", "同行人"},
		{"invisible", "\u3164\ufe0f", "", "同行人"},
		{"invisible prefix", strings.Repeat("\u3164", 20) + "小禾", "同行人", "同行人·2"},
		{"invisible after shortening", strings.Repeat("\u3164", 18) + "小禾", strings.Repeat("\u3164", 18) + "小禾", "同行人·2"},
		{"reserved spelling", "团团", "团\u200c团", "团团·2"},
		{"profile spelling", "团\u034f团", "团团", "团\u034f团·2"},
		{"invalid encoding", "小\xff禾", "", "同行人"},
		{"line break", "小禾\n", "同行人", "同行人·2"},
		{"zero width", "团\u200b团", "", "同行人"},
		{"invalid suffix", long + "\u202e", "", "同行人"},
		{"emoji variant", " 小禾❤️ ", "", "小禾❤️"},
		{"emoji joiner", "团团👩‍🚀", "团团👩‍🚀", "团团👩‍🚀·2"},
		{"trim and truncate", " " + long, "", strings.Repeat("团", 20)},
		{"shorten for suffix", long, strings.Repeat("团", 20), strings.Repeat("团", 18) + "·2"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			f := newBook()
			f.Seed("invite", "", core.Data{"enabled": true, "_digest": "sample"})
			f.Engine.Register("join", changes.Policy{Join: true, HumanOnly: true}, func(ed *changes.Editor, _ changes.Command) (changes.Result, error) {
				m, err := AddSelf(ed, tc.reserved)
				return changes.Result{Body: m.Data}, err
			})
			user := &core.User{ID: core.NewID(), DisplayName: tc.display}
			req := changes.Request{Actor: core.Actor{Via: core.Web, UserID: user.ID, Account: user}}
			res, err := f.Engine.Execute(t.Context(), req, changes.Command{Name: "join", Target: "sample"})
			if err != nil || core.Object(res.Body).String("name") != tc.want || user.DisplayName != tc.display {
				t.Fatalf("unexpected book name or changed account display name, error %v", err)
			}
		})
	}
}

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
