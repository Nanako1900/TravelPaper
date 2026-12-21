package core

import "slices"

// BookOnlyPhoto identifies illustrations excluded from every public view
// and every export. An absent or unknown origin must fail closed.
func BookOnlyPhoto(r Record) bool {
	return r.Kind == "attachment" && r.Data.String("role") == "photo" && Object(r.Data["photo"]).String("origin") != "own"
}

// Undecided reports a slot for which nobody has picked a candidate.
// Ordinary items do not have a candidate list.
func Undecided(item Data) bool {
	return item["candidates"] != nil && item.String("chosen_candidate_id") == ""
}

// CandidateIndex looks up a candidate only within its owning item.
func (d Data) CandidateIndex(id string) int {
	rows, _ := d["candidates"].([]any)
	return slices.IndexFunc(rows, func(raw any) bool { return Object(raw).String("id") == id })
}
