package changes

import "github.com/Nanako1900/TravelPaper/backend/internal/core"

// OwnsJournal checks the original account as well as the member binding.
// Names are transferable. The immutable create operation is not. The caller
// must load history, including for a deleted entry or a snapshot replay.
func (v *View) OwnsJournal(id string) bool {
	return v.ownJournals()[id]
}

func (v *View) ownJournals() map[string]bool {
	if v.authoredJournals == nil {
		v.authoredJournals = make(map[string]bool)
		for _, group := range v.image.Groups {
			if group.BookID != v.BookID || group.UserID != v.Actor.UserID || group.MemberID != v.Actor.MemberID {
				continue
			}
			for _, op := range group.Ops {
				if op.After.Kind == "journal" && op.Before == nil {
					v.authoredJournals[op.After.ID] = true
				}
			}
		}
	}
	return v.authoredJournals
}

// CreateJournal reuses the version lineage when someone undoes the first
// save and writes a new entry on the same day.
func (ed *Editor) CreateJournal(d core.Data) (core.Record, error) {
	if d.String("member_id") != ed.Actor.MemberID || d.String("date") == "" {
		return core.Record{}, &core.Error{Code: core.Forbidden}
	}
	for _, row := range ed.image.Records {
		if row.Kind != "journal" || !ed.visible(row) || row.Data["date"] != d["date"] || row.Data["member_id"] != ed.Actor.MemberID {
			continue
		}
		if row.DeletedAt == nil {
			return core.Record{}, core.Rule("already_exists")
		}
		if !ed.OwnsJournal(row.ID) {
			continue
		}
		next := row
		next.DeletedAt = nil
		next.Data = d
		return ed.historical(&row, next, "create")
	}
	return ed.Create("journal", "", d, "")
}
