package core

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// NewID creates a sortable opaque identifier. Entropy failures cannot be
// recovered from safely, just like failures from crypto/rand.Read.
func NewID() string { return uuid.Must(uuid.NewV7()).String() }

// RandomToken encodes 32 independent random bytes without padding.
func RandomToken() string {
	var buf [32]byte
	rand.Read(buf[:])
	return base64.RawURLEncoding.EncodeToString(buf[:])
}

// LinkToken re-derives a book link without storing the URL. The caller
// supplies a fixed purpose so an invitation can never act as a share.
func LinkToken(secret, purpose, bookID, nonce string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("travelpaper/" + purpose + "/v1\x00" + bookID + "\x00" + nonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// LinkDigest returns the lookup key after the caller validates its token.
func LinkDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// ValidID restricts external identifiers to canonical UUIDv7 values.
func ValidID(id string) bool {
	u, err := uuid.Parse(id)
	return err == nil && u.Version() == 7 && u.Variant() == uuid.RFC4122 && id == u.String()
}

// Data is the JSON object associated with an operation. Fields beginning with
// an underscore are private storage metadata, never accepted as user input.
type Data map[string]any

// Object returns a nested object or nil. Decoding an interface produces an
// unnamed map even when the outer type is Data.
func Object(v any) Data {
	switch obj := v.(type) {
	case Data:
		return obj
	case map[string]any:
		return Data(obj)
	default:
		return nil
	}
}

// Pick builds an explicit projection. Missing keys are represented by null.
func (d Data) Pick(keys ...string) Data {
	out := make(Data, len(keys))
	for _, k := range keys {
		out[k] = d[k]
	}
	return out
}

// SameFields compares a fixed set of JSON values, treating missing keys as null.
func (d Data) SameFields(other Data, keys ...string) bool {
	for _, key := range keys {
		if !reflect.DeepEqual(d[key], other[key]) {
			return false
		}
	}
	return true
}

// Window selects a page after the last visible key. Callers filter, order
// and validate their limit first. An unknown cursor never falls back to page one.
func Window[T any](rows []T, cursor string, limit int, key func(T) string) ([]T, any, bool) {
	if limit < 1 {
		return nil, nil, false
	}
	if cursor != "" {
		i := slices.IndexFunc(rows, func(r T) bool { return key(r) == cursor })
		if i < 0 {
			return nil, nil, false
		}
		rows = rows[i+1:]
	}
	if len(rows) > limit {
		return rows[:limit], key(rows[limit-1]), true
	}
	return rows, nil, true
}

// Page returns the common REST and MCP envelope for already projected rows.
func Page(rows []Data, cursor string, limit int, key func(Data) string) (Data, error) {
	items, next, ok := Window(rows, cursor, limit, key)
	if !ok {
		return nil, Invalid("cursor")
	}
	return Data{"items": items, "next_cursor": next}, nil
}

// String returns a string field, or the zero value if absent.
func (d Data) String(key string) string { v, _ := d[key].(string); return v }

// Bool returns a flag, false when unset.
func (d Data) Bool(key string) bool { v, _ := d[key].(bool); return v }

// Int64 reports if a value is an exact signed integer.
func Int64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

// Decode preserves exact integer amounts in nested documents.
func Decode(b []byte, dst any) error {
	if !json.Valid(b) {
		return fmt.Errorf("invalid JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	return dec.Decode(dst)
}

// Clone detaches JSON data, preserving null and arbitrary precision numbers.
// A non-JSON value is a programming error, never derived from user input.
func Clone[T any](value T) T {
	var dst T
	b, err := json.Marshal(value)
	if err != nil || Decode(b, &dst) != nil {
		panic("invalid internal document")
	}
	return dst
}

// Key is scoped to one book. Day keys use local dates.
type Key struct {
	Kind string `json:"kind"`
	ID   string `json:"key"`
}

// Record stores versioned data. PrivateTo is an account ID rather than a
// reassignable member ID. Never serialize a Record directly to a caller.
type Record struct {
	Key
	BookID    string     `json:"book_id"`
	Version   int64      `json:"version"`
	Data      Data       `json:"data"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	By        string     `json:"updated_by_member_id"`
	PrivateTo string     `json:"private_to,omitempty"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

// Public returns only non-internal fields. Resource-specific projections
// supply computed fields and enforce narrower field allowlists.
func (r Record) Public() Data {
	out := maps.Clone(r.Data)
	if out == nil {
		out = Data{}
	}
	if r.Kind == "day" {
		out["date"] = r.ID
	} else {
		out["id"] = r.ID
		out["book_id"] = r.BookID
		out["created_at"] = r.CreatedAt
		out["updated_at"] = r.UpdatedAt
	}
	out["version"] = r.Version
	out["updated_by_member_id"] = r.By
	return Object(PublicValue(out))
}

// User is the local account projection, independent of the login provider.
type User struct {
	ID          string  `json:"id"`
	DisplayName string  `json:"display_name"`
	AvatarURL   *string `json:"avatar_url"`
}

// PublicValue removes storage-only keys from nested objects and arrays.
func PublicValue(v any) any {
	out := Clone(v)
	stripInternal(out)
	return out
}

// Values have been detached and normalized to JSON maps and slices. Removing
// storage metadata here must never change the edit used by a later revert.
func stripInternal(v any) {
	switch obj := v.(type) {
	case map[string]any:
		for k, value := range obj {
			if strings.HasPrefix(k, "_") {
				delete(obj, k)
			} else {
				stripInternal(value)
			}
		}
	case []any:
		for _, value := range obj {
			stripInternal(value)
		}
	}
}
