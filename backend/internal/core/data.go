package core

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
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
