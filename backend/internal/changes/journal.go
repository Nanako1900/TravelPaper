package changes

import "github.com/Nanako1900/TravelPaper/backend/internal/core"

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
		next := row
		next.DeletedAt = nil
		next.Data = d
		return ed.historical(&row, next, "create")
	}
	return ed.Create("journal", "", d, "")
}
