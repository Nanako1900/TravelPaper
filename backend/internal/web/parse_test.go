package web

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func invalidField(t *testing.T, err error, field string) {
	t.Helper()
	e, ok := errors.AsType[*core.Error](err)
	if !ok || e.Code != core.InvalidRequest || !reflect.DeepEqual(e.Fields, []string{field}) {
		t.Fatalf("want invalid %s, got %#v", field, e)
	}
}

func TestSingleQuotedDecimalVersion(t *testing.T) {
	for _, n := range []struct {
		header string
		want   int64
	}{{`"0"`, 0}, {`"1"`, 1}, {`"999999999999999"`, 999999999999999}} {
		got, err := parseVersion([]string{n.header}, matchRequired)
		if err != nil || got == nil || *got != n.want {
			t.Fatalf("version %s", n.header)
		}
	}
	for _, header := range [][]string{nil, {""}, {"1"}, {`W/"1"`}, {`"01"`}, {`"+1"`}, {`"-1"`}, {`"1","2"`}, {`"1"`, `"1"`}, {`"1000000000000000"`}, {"*"}} {
		_, err := parseVersion(header, matchRequired)
		invalidField(t, err, "If-Match")
	}
	if n, err := parseVersion(nil, matchOptional); err != nil || n != nil {
		t.Fatal("omitted conditional version")
	}
	_, err := parseVersion([]string{`"1"`}, noMatch)
	invalidField(t, err, "If-Match")
}

func TestJSONInputRejectsDuplicatePrivateInvalidAndDeepObjects(t *testing.T) {
	const valid = `{"a":[null,{},9007199254740993],"b":false}`
	parse := func(body, media, method string, policy bodyPolicy) (core.Data, error) {
		r := httptest.NewRequestWithContext(t.Context(), method, "/", strings.NewReader(body))
		r.Header.Set("Content-Type", media)
		return readObject(r, policy)
	}
	got, err := parse(valid, "application/merge-patch+json; charset=utf-8", "PATCH", requiredObject)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := got["a"].([]any)
	if !ok || len(a) != 3 || a[0] != nil || core.Object(a[1]) == nil || got["b"] != false {
		t.Fatal(got)
	}
	if n, exact := core.Int64(a[2]); !exact || n != 9007199254740993 {
		t.Fatal(a)
	}
	for _, body := range []string{"", "null", "[]", "{}{}", `{"a":null,"a":1}`, `{"a":[{"_user_id":true}]}`, `{"s":"\u0000"}`, `{"\u0000":null}`, `{"x":"` + "\xff" + `"}`, `{"a":` + strings.Repeat("[", 33) + strings.Repeat("]", 33) + "}"} {
		_, err = parse(body, "application/json", "PATCH", requiredObject)
		invalidField(t, err, "body")
	}
	for _, media := range []string{"", "text/plain", "application/merge-patch+json"} {
		_, err = parse(valid, media, "POST", requiredObject)
		invalidField(t, err, "Content-Type")
	}
	if v, emptyErr := parse("", "", "POST", optionalObject); emptyErr != nil || v == nil || len(v) != 0 {
		t.Fatal("empty action")
	}
}

func TestCommandValidatesSingleHeaderScopes(t *testing.T) {
	id := core.NewID()
	for _, tc := range []struct {
		method, field string
		values        []string
	}{
		{"POST", "X-Change-Set", []string{"bad"}}, {"POST", "X-Change-Set", []string{id, id}},
		{"PATCH", "Idempotency-Key", []string{"k"}}, {"POST", "Idempotency-Key", []string{" "}}, {"POST", "Idempotency-Key", []string{""}}, {"POST", "Idempotency-Key", []string{"k", "k"}}, {"POST", "Idempotency-Key", []string{strings.Repeat("a", 129)}},
	} {
		r := httptest.NewRequestWithContext(t.Context(), tc.method, "/", nil)
		for _, v := range tc.values {
			r.Header.Add(tc.field, v)
		}
		_, _, err := command(r, core.Actor{}, "test", "id", noMatch, optionalObject)
		invalidField(t, err, tc.field)
	}
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	r.Header.Set("Idempotency-Key", "write-1")
	r.Header.Set("X-Change-Set", id)
	req, _, err := command(r, core.Actor{}, "test", "id", noMatch, optionalObject)
	if err != nil || req.IdempotencyKey != "write-1" || req.GroupID != id {
		t.Fatal("valid headers not forwarded")
	}
}
