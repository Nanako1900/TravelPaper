package sharing_test

import (
	"errors"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/sharing"
)

func TestShareDeadlineUsesLastLocalDayAcrossDSTThenKeepsExactInstant(t *testing.T) {
	for _, tc := range []struct{ zone, day, until string }{
		{"Asia/Tokyo", "2026-12-31", "2026-12-31T15:00:00Z"},
		{"America/New_York", "2026-03-08", "2026-03-09T04:00:00Z"},
		{"America/New_York", "2026-11-01", "2026-11-02T05:00:00Z"},
		{"America/Santiago", "2026-09-05", "2026-09-06T04:00:00Z"},
		{"Pacific/Apia", "2011-12-29", "2011-12-30T10:00:00Z"},
	} {
		t.Run(tc.zone+"/"+tc.day, func(t *testing.T) {
			s := setup(tc.zone)
			until, err := time.Parse(time.RFC3339, tc.until)
			if err != nil {
				t.Fatal(err)
			}
			s.Now = until.Add(-time.Microsecond)
			view := s.put(t, 0, core.Data{"enabled": true, "expires_on": tc.day})
			if view["expires_on"] != tc.day || view["expires_at"] != tc.until {
				t.Fatalf("wrong end of day: %v %v", view["expires_on"], view["expires_at"])
			}
			token := view.String("token")
			s.check(t, token, true)
			s.Seed("book", s.BookID, core.Data{"title": "星原", "timezone": "Pacific/Honolulu"})
			if s.get(t)["expires_at"] != tc.until {
				t.Fatal("timezone edit changed deadline")
			}
			s.Now = until
			s.check(t, token, false)
			refreshed := s.put(t, 1, core.Data{"expires_on": nil})
			if refreshed["expires_at"] != nil || refreshed["expires_on"] != nil || refreshed["token"] == token {
				t.Fatal("extension reused expired share or kept deadline")
			}
			s.check(t, token, false)
			s.check(t, refreshed.String("token"), true)
		})
	}
}

func TestShareCanBeRevokedAfterLocalDateOverflows(t *testing.T) {
	for _, tc := range []struct{ instant, zone, day string }{
		{"9999-12-31T23:00:00Z", "Asia/Tokyo", "9999-12-31"},
		{"0000-01-01T01:00:00Z", "Pacific/Honolulu", "0000-01-01"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			s := setup("UTC")
			s.Now = time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
			first := s.put(t, 0, core.Data{"enabled": true, "expires_at": tc.instant})
			if first["expires_on"] != tc.day {
				t.Fatal("representable UTC date was lost")
			}
			token := first.String("token")
			s.Seed("book", s.BookID, core.Data{"title": "示例之旅", "timezone": tc.zone})
			after := s.get(t)
			if after["expires_on"] != nil || after["expires_at"] != tc.instant || after["token"] != token {
				t.Fatal("timezone change altered the fixed expiry or returned an invalid date")
			}
			s.check(t, token, true)
			closed := s.put(t, 1, core.Data{"enabled": false})
			if closed["token"] != nil || closed["expires_at"] != tc.instant {
				t.Fatal("closing the link changed the deadline or kept a token")
			}
			s.check(t, token, false)
		})
	}
}

func TestShareAbsoluteDeadlineAndUnrelatedEditsPreservePrecision(t *testing.T) {
	s := setup("Asia/Tokyo")
	const instant = "2026-03-06T15:00:00.000000001Z"
	token := s.put(t, 0, core.Data{"enabled": true, "expires_at": instant}).String("token")
	got := s.put(t, 1, core.Data{"include": core.Data{"stay_names": true}})
	if got["expires_at"] != instant || got["expires_on"] != "2026-03-07" || got["token"] != token {
		t.Fatal("lost sub-second expiration during unrelated edit")
	}
	s.Now = time.Date(2026, 3, 6, 15, 0, 0, 0, time.UTC)
	s.check(t, token, true)
	s.Now = s.Now.Add(time.Microsecond)
	s.check(t, token, false)
	renewed := s.put(t, 2, core.Data{"expires_at": nil})
	if renewed["expires_at"] != nil || renewed["expires_on"] != nil || renewed["token"] == token {
		t.Fatal("clearing deadline failed")
	}
	s.check(t, renewed.String("token"), true)
	s.check(t, token, false)
}

func TestShareInputRejectsUntrustedFieldsMalformedTimesAndPublicJournals(t *testing.T) {
	version := int64(1)
	tests := []struct {
		key     string
		invalid any
		field   string
	}{
		{"token", "x", "body"}, {"_digest", "x", "body"}, {"url", "x", "body"}, {"user_id", core.NewID(), "body"}, {"mode", "snapshot", "mode"}, {"mode", nil, "mode"},
		{"rotate", true, "rotate"}, {"rotate", nil, "rotate"}, {"enabled", 1, "enabled"},
		{"include", nil, "include"}, {"include", core.Data{"ledger": "false"}, "include"}, {"include", core.Data{"journals": true}, "include"}, {"include", core.Data{"bookings": true}, "include"},
		{"expires_on", "2026-02-29", "expires_on"}, {"expires_on", 1, "expires_on"}, {"expires_on", "2011-12-30", "expires_on"},
		{"expires_at", true, "expires_at"}, {"expires_at", "2026-02-29T01:01:01Z", "expires_at"}, {"expires_at", "2026-12-28T01:01:01+00:00", "expires_at"},
		{"expires_at", "2026-12-28T01:01:01.0000000001Z", "expires_at"}, {"expires_at", "2026-12-28T01:01:01,1Z", "expires_at"},
		{"expires_at", "2026-12-28T24:01:00Z", "expires_at"}, {"expires_at", "2026-12-28", "expires_at"},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			s := setup("Pacific/Apia")
			s.put(t, 0, core.Data{"enabled": false, "mode": "live", "include": core.Data{"ledger": false}})
			base := s.Image
			_, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Version: &version, Input: core.Data{tc.key: tc.invalid}})
			d := denied(t, err, core.InvalidRequest)
			if !reflect.DeepEqual(d.Fields, []string{tc.field}) || base != s.Image {
				t.Fatalf("expected only field %s, unchanged", tc.field)
			}
		})
	}
	s := setup("UTC")
	s.put(t, 0, core.Data{"enabled": true})
	_, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Version: &version, Input: core.Data{"expires_on": nil, "expires_at": nil}})
	if !reflect.DeepEqual(denied(t, err, core.InvalidRequest).Fields, []string{"expires_at", "expires_on"}) {
		t.Fatal("ambiguous expiration input")
	}
	for key, value := range (core.Data{"expires_on": "9999-12-31", "expires_at": "0000-01-01T00:00:00Z"}) {
		_, err = s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Version: &version, Input: core.Data{key: value}})
		if !reflect.DeepEqual(denied(t, err, core.InvalidRequest).Fields, []string{key}) {
			t.Fatalf("out of range %s", key)
		}
	}
}

func TestShareConfigurationAndStoredDateFailuresRollback(t *testing.T) {
	for _, tc := range []struct {
		zone   string
		adjust func(*sharing.Service)
		step   string
	}{
		{"UTC", func(s *sharing.Service) { s.Secret = strings.Repeat(" ", 36) }, "configure link"},
		{"UTC", func(s *sharing.Service) { s.Secret = strings.Repeat("a", 31) }, "configure link"},
		{"UTC", func(s *sharing.Service) { s.PublicURL = "" }, "configure link"},
		{"Local", func(*sharing.Service) {}, "load book timezone"},
		{"", func(*sharing.Service) {}, "load book timezone"},
		{"invalid/zone", func(*sharing.Service) {}, "load book timezone"},
	} {
		s := setup(tc.zone)
		tc.adjust(&s.link)
		s.Engine = changes.NewWithRepository(s.Fixture)
		s.link.Register(s.Engine)
		before := s.Image
		_, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Version: new(int64), Input: core.Data{"enabled": true, "expires_on": "2026-12-19"}})
		var found bool
		for e := err; e != nil; e = errors.Unwrap(e) {
			if step, ok := errors.AsType[*diagnostic.StepError](e); ok && step.Module == "sharing" && step.Step == tc.step {
				found = true
			}
		}
		if !found || before != s.Image {
			t.Errorf("missing failed step %s or committed bad data", tc.step)
		}
	}
	s := setup("UTC")
	s.Seed("share", s.BookID, core.Data{"mode": "live", "expires_at": "invalid"})
	err := s.Engine.Read(t.Context(), s.Actor, s.BookID, func(v *changes.View) error {
		_, err := s.link.Settings(v)
		return err
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("corrupt expiry was silently ignored")
	}
}
