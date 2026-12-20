package changes

import (
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// NextMemberOrder never recycles a color/order after a member creation has
// been undone. Restoring a name must still be able to keep its old position.
func (v *View) NextMemberOrder() int64 {
	var highest int64
	for _, r := range v.image.Records {
		if r.BookID == v.BookID && r.Kind == "member" {
			n, _ := core.Int64(r.Data["order"])
			highest = max(highest, n)
		}
	}
	return highest + 1
}

// MemberReferenced checks structured references, including tombstones and
// private rows. It reveals no document content, owner, count or location.
func (v *View) MemberReferenced(id string) bool {
	if id == "" {
		return false
	}
	for _, r := range v.image.Records {
		if r.BookID == v.BookID && !v.retracted[r.Key] && references("", r.Data, id) {
			return true
		}
	}
	return false
}

func references(key string, value any, id string) bool {
	switch v := value.(type) {
	case string:
		return v == id && (key == "participant_ids" || key == "member_id" || strings.HasSuffix(key, "_member_id"))
	case []any:
		for _, elem := range v {
			if references(key, elem, id) {
				return true
			}
		}
	default:
		for field, elem := range core.Object(v) {
			if references(field, elem, id) {
				return true
			}
		}
	}
	return false
}
