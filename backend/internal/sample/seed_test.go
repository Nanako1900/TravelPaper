package sample

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

type identityStore struct {
	profiles []account.Profile
	who      core.Actor
	err      error
}

func (s *identityStore) DevelopmentAccount(_ context.Context, p account.Profile) (core.Actor, error) {
	s.profiles = append(s.profiles, p)
	return s.who, s.err
}
func TestSamplePreservesAnExistingExampleAndUsesDevOnly(t *testing.T) {
	f := testkit.New()
	users := &identityStore{who: f.Actor}
	made, err := Seed(t.Context(), f.Engine, users, time.Now())
	if made || err != nil || len(users.profiles) != 1 || users.profiles[0] != (account.Profile{Name: "阿树", Subject: "阿树", Provider: "dev"}) || len(f.Image.Groups) != 0 {
		t.Fatal("unexpected write on repeat")
	}
}
func TestSampleAccountFailureHasNoUserData(t *testing.T) {
	f := testkit.New()
	users := &identityStore{err: fs.ErrInvalid}
	made, err := Seed(t.Context(), f.Engine, users, time.Now())
	if made || !errors.Is(err, fs.ErrInvalid) || len(f.Image.Groups) != 0 {
		t.Fatal("missing sample failure")
	}
	var out bytes.Buffer
	diagnostic.Failure(diagnostic.New(&out, slog.LevelInfo, "", ""), "seed example", err)
	s := out.String()
	if !strings.Contains(s, `"module":"sample"`) || !strings.Contains(s, `"step":"resolve first account"`) || !strings.Contains(s, `"reason":"invalid argument"`) || strings.Contains(s, "阿树") {
		t.Error(s)
	}
	t.Log(s)
}
