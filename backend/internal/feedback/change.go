package feedback

import (
	"context"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

var (
	invalidTransition = core.Rule("feedback_transition_invalid")
	invalidLink       = core.Rule("feedback_duplicate_invalid")
	replyLimit        = core.Rule("feedback_reply_limit")
	taskPattern       = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,15}-[1-9][0-9]{0,9}$`)
	decisions         = map[string]string{"fix": "planned", "decline": "declined", "ask": "asking"}
	transitions       = map[string][]string{
		"received":    {"asking", "considering", "planned", "declined"},
		"asking":      {"considering", "planned", "declined"},
		"considering": {"planned", "declined", "asking"},
		"planned":     {"fixing", "considering", "declined"},
		"fixing":      {"released", "considering", "declined"},
		"released":    {"fixing"},
	}
)

func value(d core.Data, key string) *string {
	s, ok := d[key].(string)
	if !ok {
		return nil
	}
	return &s
}

func (f *entry) reply(d core.Data, resolve bool, now time.Time) (event, error) {
	e := event{actor: "submitter", from: f.status, kind: d.String("kind"), text: d.String("text")}
	if resolve {
		if len(d) != 0 {
			return e, core.Invalid("body")
		}
		if f.status != "released" {
			return e, invalidTransition
		}
		e.kind, f.status, f.parent = "resolve", "closed", nil
		return e, nil
	}
	_, hasText := d["text"]
	if !fields.Only(d, "kind", "text") || (hasText || e.kind != "still_broken") && !fields.Text(d["text"], 2000) {
		return e, core.Invalid("body")
	}
	switch e.kind {
	case "answer":
		if f.status != "asking" {
			return e, invalidTransition
		}
		if f.exchanges >= 10 {
			return e, replyLimit
		}
		f.exchanges++
	case "still_broken":
		if f.status != "released" {
			return e, invalidTransition
		}
		f.parent = nil
	case "reopen":
		if f.reopened || (f.status != "declined" && f.status != "closed") || f.status == "closed" && !now.Before(f.since.Add(30*24*time.Hour)) {
			return e, invalidTransition
		}
		f.reopened = true
	default:
		return e, core.Invalid("kind")
	}
	f.status = "received"
	return e, nil
}

func (f *entry) message(d core.Data, e *event) error {
	_, hasPhrase := d["phrase"]
	_, hasText := d["text"]
	_, send := d["send_draft"]
	_, draft := d["draft"]
	if f.status != "asking" && f.status != "declined" {
		if hasPhrase || hasText || send || draft {
			return invalidTransition
		}
		return nil
	}
	switch {
	case hasPhrase && !hasText && !send && !draft:
		e.phrase = d.String("phrase")
		if phrases[e.phrase] != f.status {
			return core.Invalid("phrase")
		}
	case hasText && !hasPhrase && !send && !draft:
		e.text = d.String("text")
	case send && !hasText && !hasPhrase && d.Bool("send_draft"):
		if draft {
			e.text = d.String("draft")
		} else if f.draft != nil {
			e.text = *f.draft
		}
	default:
		return invalidTransition
	}
	if e.phrase == "" && !fields.Text(e.text, 300) {
		return core.Invalid("text")
	}
	if f.status == "asking" {
		if f.exchanges >= 9 {
			return replyLimit
		}
		f.exchanges++
	}
	return nil
}

func (f *entry) release(d core.Data) error {
	if f.status != "released" {
		if d["fixed_in_commit"] != nil || d["fixed_in_build"] != nil {
			return invalidTransition
		}
		return nil
	}
	if f.payload.String("platform") == "ios" {
		if d["fixed_in_commit"] != nil || !fields.Integer(d["fixed_in_build"], 1, math.MaxInt32) {
			return invalidTransition
		}
		n, _ := core.Int64(d["fixed_in_build"])
		f.build = new(int(n))
	} else {
		if d["fixed_in_build"] != nil || !commitPattern.MatchString(d.String("fixed_in_commit")) {
			return invalidTransition
		}
		f.commit = value(d, "fixed_in_commit")
	}
	return nil
}

func (f *entry) transition(d core.Data, e *event) error {
	target := d.String("status")
	if !slices.Contains(transitions[f.status], target) {
		return invalidTransition
	}
	if f.status == "considering" && e.actor == "processor" && (f.decision == nil || decisions[*f.decision] != target) {
		return invalidTransition
	}
	f.status = target
	e.kind = "transition"
	if err := f.message(d, e); err != nil {
		return err
	}
	if err := f.release(d); err != nil {
		return err
	}
	if target == "considering" || target == "declined" {
		f.parent = nil
	}
	return nil
}

func validatePatch(d core.Data, owner bool) error {
	keys := []string{"status", "phrase", "draft", "task_id", "duplicate_of", "fixed_in_build", "fixed_in_commit"}
	if owner {
		keys = append(keys, "decision", "send_draft", "text")
	}
	if len(d) == 0 || !fields.Only(d, keys...) {
		return core.Invalid("body")
	}
	if d["task_id"] != nil && !taskPattern.MatchString(d.String("task_id")) {
		return core.Invalid("task_id")
	}
	if d["draft"] != nil && !fields.Text(d["draft"], 300) {
		return core.Invalid("draft")
	}
	if d["decision"] != nil && decisions[d.String("decision")] == "" {
		return core.Invalid("decision")
	}
	if d["duplicate_of"] != nil && !core.ValidID(d.String("duplicate_of")) {
		return core.Invalid("duplicate_of")
	}
	return nil
}

func (tx transaction) patch(ctx context.Context, f *entry, scope Scope, d core.Data) (event, error) {
	e := event{actor: scope.actor(), from: f.status, private: true}
	if err := validatePatch(d, scope.Owner); err != nil {
		return e, err
	}
	if _, ok := d["task_id"]; ok {
		f.task = value(d, "task_id")
		if len(d) == 1 {
			e.kind = "task"
			return e, nil
		}
	}
	if _, ok := d["duplicate_of"]; ok && fields.Only(d, "duplicate_of", "task_id") {
		e.private = false
		err := tx.link(ctx, f, d.String("duplicate_of"), &e)
		return e, err
	}
	if _, ok := d["decision"]; ok && fields.Only(d, "decision", "task_id") {
		if f.status != "considering" {
			return e, invalidTransition
		}
		f.decision = value(d, "decision")
		e.kind = "decision"
		return e, nil
	}
	if _, ok := d["draft"]; ok && fields.Only(d, "draft", "task_id") {
		if !slices.Contains(transitions[f.status], "asking") && !slices.Contains(transitions[f.status], "declined") {
			return e, invalidTransition
		}
		f.draft = value(d, "draft")
		e.kind = "draft"
		return e, nil
	}
	if _, ok := d["decision"]; ok {
		return e, core.Invalid("decision")
	}
	if _, ok := d["duplicate_of"]; ok {
		return e, core.Invalid("duplicate_of")
	}
	e.private = false
	err := f.transition(d, &e)
	return e, err
}

// Change performs one versioned action. Timed closure is committed even if
// the request is stale; return the conflict only after committing the system event.
func (s Service) Change(ctx context.Context, scope Scope, id string, version int64, d core.Data, resolve bool) (core.Data, error) {
	var result core.Data
	var conflict error
	err := s.run(ctx, true, func(tx transaction) error {
		f, err := tx.get(ctx, id, scope)
		if err != nil {
			return err
		}
		if err = tx.closeDue(ctx, &f); err != nil {
			return err
		}
		if f.version != version {
			current, readErr := tx.detail(ctx, f, scope)
			conflict = &core.Error{Code: core.VersionConflict, Current: current}
			return readErr
		}
		var e event
		if scope.Owner || scope.Processor {
			e, err = tx.patch(ctx, &f, scope, d)
		} else {
			e, err = f.reply(d, resolve, tx.now)
		}
		if err != nil {
			return err
		}
		if err = tx.save(ctx, &f, e); err != nil {
			return err
		}
		if e.from != f.status {
			if err = tx.propagate(ctx, f, false); err != nil {
				return err
			}
		}
		result, err = tx.detail(ctx, f, scope)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, conflict
}
