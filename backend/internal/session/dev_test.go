package session

import (
	"errors"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestDevelopmentAccountRefusesNonLocalProfilesBeforeAccess(t *testing.T) {
	base := account.Profile{Provider: "dev", Name: "阿树", Subject: "阿树"}
	for _, change := range []func(*account.Profile){
		func(p *account.Profile) { p.Provider = "nanako" },
		func(p *account.Profile) { p.Name = "小禾" },
		func(p *account.Profile) { p.Picture = new(string) },
		func(p *account.Profile) { p.Subject = "" },
	} {
		p := base
		change(&p)
		who, err := (Reader{}).DevelopmentAccount(t.Context(), p)
		if denial, ok := errors.AsType[*core.Error](err); !ok || denial.Code != core.Forbidden || who.UserID != "" {
			t.Fatal("unverified local identity")
		}
		token, err := (Reader{}).IssueDevApp(t.Context(), p, "模拟器")
		if denial, ok := errors.AsType[*core.Error](err); !ok || denial.Code != core.Forbidden || token != "" {
			t.Fatal("unverified local identity received an app session")
		}
	}
}
