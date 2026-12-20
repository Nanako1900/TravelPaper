package completeness

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func separator(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r)
}

// A city by itself can be a destination. Flag it only as a separate label
// alongside other title text, never as part of a place name.
func cityLabel(title, city string) bool {
	title, city = strings.ToLower(title), strings.ToLower(city)
	if city == "" || title == city {
		return false
	}
	for i := range title {
		if !strings.HasPrefix(title[i:], city) {
			continue
		}
		end := i + len(city)
		before, _ := utf8.DecodeLastRuneInString(title[:i])
		after, _ := utf8.DecodeRuneInString(title[end:])
		if (i == 0 || separator(before)) && (end == len(title) || separator(after)) {
			return true
		}
	}
	return false
}

func statusLabel(title string) bool {
	for _, label := range []string{
		"首选", "备选", "候选", "待定", "推荐", "已订", "未订", "待订",
		"已预订", "未预订", "待预订", "已确认", "待确认",
	} {
		if strings.Contains(title, label) {
			return true
		}
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(title), separator) {
		switch word {
		case "preferred", "recommended", "alternative", "alternate", "backup", "candidate", "undecided", "tbd",
			"booked", "unbooked", "pending", "confirmed", "unconfirmed":
			return true
		}
	}
	return false
}
