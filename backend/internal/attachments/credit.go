package attachments

import (
	"maps"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

var creditFields = []string{"origin", "source_name", "source_url"}

// Resolve defaults under the book lock on a copy. Storage retries and
// idempotency checks must keep seeing the caller's original command.
func creditAtUpload(v *changes.View, input core.Data) core.Data {
	if input.String("origin") != "own" {
		return input
	}
	p := core.Data{"source_url": nil}
	maps.Copy(p, input)
	if p["source_name"] == nil {
		member, _ := v.Get("member", v.Actor.MemberID)
		p["source_name"] = member.Data.String("name")
	}
	return p
}

func validCreditInput(p core.Data) bool {
	return fields.Only(p, creditFields...) && validCreditValues(p, true)
}

func validStoredCredit(p core.Data) bool {
	return fields.Only(p, creditFields...) && ValidPhotoCredit(p)
}

// ValidPhotoCredit requires a complete stored source, including the nullable
// URL. Projections still whitelist individual fields instead of copying p.
func ValidPhotoCredit(p core.Data) bool {
	_, hasURL := p["source_url"]
	return hasURL && validCreditValues(p, false)
}

func validCreditValues(p core.Data, allowDefault bool) bool {
	origin := p.String("origin")
	if origin != "own" && origin != "external" && origin != "ai_generated" {
		return false
	}
	if !allowDefault || origin != "own" || p["source_name"] != nil {
		if !fields.Text(p["source_name"], 200) || strings.IndexFunc(p.String("source_name"), unicode.IsControl) >= 0 {
			return false
		}
	}
	if origin == "own" && p["source_url"] == nil {
		return true
	}
	s := p.String("source_url")
	return strings.HasPrefix(s, "https://") && fields.URL(s)
}
