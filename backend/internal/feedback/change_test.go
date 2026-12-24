package feedback

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestImageQuota(t *testing.T) {
	if checkImageQuota((2<<30)-ImageLimit, ImageLimit) != nil || checkImageQuota((2<<30)-ImageLimit+1, ImageLimit) == nil {
		t.Fatal("site quota boundary")
	}
}

func TestCatalogMatchesRegistries(t *testing.T) {
	for name, lookup := range map[string]map[string]string{"modules": modules, "phrases": phrases} {
		b, err := fs.ReadFile(os.DirFS("../../../docs/contract"), "feedback-"+name+".json")
		if err != nil {
			t.Fatal(err)
		}
		var rows []struct{ Code, Page, Status string }
		if err = json.Unmarshal(b, &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != len(lookup) {
			t.Fatal("run go generate ./internal/feedback")
		}
		for _, r := range rows {
			if lookup[r.Code] != r.Page+r.Status {
				t.Fatalf("%s: run go generate ./internal/feedback", r.Code)
			}
		}
	}
}

func TestTransitionMatrix(t *testing.T) {
	allowed := map[string][]string{
		"received":    {"asking", "considering", "planned", "declined"},
		"asking":      {"considering", "planned", "declined"},
		"considering": {"planned", "declined", "asking"},
		"planned":     {"fixing", "considering", "declined"},
		"fixing":      {"released", "considering", "declined"},
		"released":    {"fixing"},
		"declined":    nil, "closed": nil,
	}
	for from, targets := range allowed {
		for to := range allowed {
			t.Run(from+"_"+to, func(t *testing.T) {
				d := core.Data{"status": to}
				switch to {
				case "asking":
					d["phrase"] = "ask.frequency"
				case "declined":
					d["phrase"] = "decline.scope"
				case "released":
					d["fixed_in_commit"] = "0123456789ab"
				}
				for _, actor := range []string{"owner", "processor"} {
					for _, decision := range []string{"", "fix", "decline", "ask"} {
						f := entry{status: from, payload: core.Data{"platform": "web"}}
						if decision != "" {
							f.decision = &decision
						}
						err := f.transition(d, &event{actor: actor, from: from})
						want := slices.Contains(targets, to)
						if from == "considering" && actor == "processor" {
							want = want && map[string]string{"fix": "planned", "decline": "declined", "ask": "asking"}[decision] == to
						}
						if want && (err != nil || f.status != to) || !want && !errors.Is(err, invalidTransition) {
							t.Errorf("%s decision %q accepted=%t expected %t", actor, decision, err == nil, want)
						}
					}
				}
			})
		}
	}
}

func TestSubmitterMatrix(t *testing.T) {
	now := time.Now()
	for _, status := range []string{"received", "asking", "considering", "planned", "fixing", "released", "declined", "closed"} {
		for _, kind := range []string{"answer", "still_broken", "reopen", "resolve"} {
			f := entry{status: status, since: now}
			d := core.Data{"kind": kind, "text": "示例之旅"}
			if kind == "resolve" {
				d = core.Data{}
			}
			_, err := f.reply(d, kind == "resolve", now)
			want := kind == "answer" && status == "asking" || (kind == "still_broken" || kind == "resolve") && status == "released" || kind == "reopen" && (status == "declined" || status == "closed")
			if want != (err == nil) || (!want && !errors.Is(err, invalidTransition)) {
				t.Errorf("%s %s: %v", status, kind, err)
			}
		}
	}
}

func TestFollowMatrix(t *testing.T) {
	for _, from := range []string{"received", "asking", "planned", "fixing", "released"} {
		for _, to := range []string{"planned", "fixing", "released"} {
			p := entry{status: to, payload: core.Data{"platform": "ios"}}
			if to == "released" {
				p.build = new(42)
			}
			f := entry{status: from, payload: core.Data{"platform": "ios"}}
			f.follow(p)
			if f.status != to || to == "released" && (f.build == nil || *f.build != 42) {
				t.Errorf("%s → %s", from, to)
			}
		}
	}
}
