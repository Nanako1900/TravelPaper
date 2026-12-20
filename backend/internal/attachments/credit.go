package attachments

import (
	"maps"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

var creditFields = []string{"origin", "source_name", "author", "source_url", "license"}

// Resolve defaults under the book lock on a copy. Storage retries and
// idempotency checks must keep seeing the caller's original command.
func creditAtUpload(v *changes.View, input core.Data) core.Data {
	if input.String("origin") != "own" {
		return input
	}
	member, _ := v.Get("member", v.Actor.MemberID)
	name := member.Data.String("name")
	p := core.Data{"source_name": name, "author": name, "source_url": nil, "license": nil}
	maps.Copy(p, input)
	return p
}

func validCreditInput(p core.Data) bool {
	return fields.Only(p, creditFields...) && validCreditValues(p)
}

func validStoredCredit(p core.Data) bool {
	return fields.Only(p, creditFields...) && ValidPhotoCredit(p)
}

// ValidPhotoCredit checks all five saved fields without filling in missing
// values. Public projections must still select only the fields they expose.
func ValidPhotoCredit(p core.Data) bool {
	for _, key := range creditFields {
		if _, present := p[key]; !present {
			return false
		}
	}
	return validCreditValues(p)
}

func validCreditValues(p core.Data) bool {
	origin := p.String("origin")
	if origin != "own" && origin != "external" && origin != "ai_generated" {
		return false
	}
	for _, field := range []string{"source_name", "author", "license"} {
		value, present := p[field]
		if origin == "own" && (!present || field == "license" && value == nil) {
			continue
		}
		if !fields.Text(value, 200) || strings.IndexFunc(p.String(field), unicode.IsControl) >= 0 {
			return false
		}
	}
	if origin == "own" && p["source_url"] == nil {
		return true
	}
	s := p.String("source_url")
	return strings.HasPrefix(s, "https://") && fields.URL(s)
}
