package album

import (
	"encoding/base64"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Position is a snapshot of the last sort key. Looking up the row again
// would move the boundary if somebody filed or deleted the photo meanwhile.
type Position struct {
	ID    string
	Date  *string
	Taken *time.Time
	At    time.Time
}

func photoCursor(p Photo) string {
	var day, taken string
	if p.Date != nil {
		day = *p.Date
	}
	if p.Taken != nil {
		taken = p.Taken.UTC().Format(time.RFC3339Nano)
	}
	return cursor("p", day, taken, p.Created, p.ID)
}

// ActivityCursor records the upload window's old timestamp even when a
// subsequent upload will move the window back to the top of the list.
func ActivityCursor(d core.Data) string {
	at, _ := d["last_uploaded_at"].(time.Time)
	return cursor("a", "", "", at, d.String("id"))
}

func cursor(kind, day, taken string, at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join([]string{kind, day, taken, at.UTC().Format(time.RFC3339Nano), id}, "|")))
}

// ParseCursor validates externally supplied keys. The caller always applies
// membership, ownership and filter conditions independently of the cursor.
func ParseCursor(raw string, activity bool) (Position, error) {
	invalid := core.Invalid("cursor")
	if len(raw) > 512 {
		return Position{}, invalid
	}
	data, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil {
		return Position{}, invalid
	}
	fieldsOfKey := strings.Split(string(data), "|")
	if len(fieldsOfKey) != 5 || !core.ValidID(fieldsOfKey[4]) {
		return Position{}, invalid
	}
	kind, day, taken := fieldsOfKey[0], fieldsOfKey[1], fieldsOfKey[2]
	if activity && (kind != "a" || day != "" || taken != "") || !activity && kind != "p" {
		return Position{}, invalid
	}
	pos := Position{ID: fieldsOfKey[4]}
	if day != "" {
		if !fields.Date(day) {
			return Position{}, invalid
		}
		pos.Date = &day
	}
	if taken != "" {
		t, e := time.Parse(time.RFC3339Nano, taken)
		if e != nil || !strings.HasSuffix(taken, "Z") {
			return Position{}, invalid
		}
		pos.Taken = &t
	}
	pos.At, err = time.Parse(time.RFC3339Nano, fieldsOfKey[3])
	if err != nil || !strings.HasSuffix(fieldsOfKey[3], "Z") {
		return Position{}, invalid
	}
	return pos, nil
}
