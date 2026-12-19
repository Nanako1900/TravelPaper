// Package sample creates the development example through the same registered
// commands as the web application. No record writes or SQL live here.
package sample

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/account"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/companions"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/identity"
)

// Accounts resolves only local development identities.
type Accounts interface {
	DevelopmentAccount(context.Context, account.Profile) (core.Actor, error)
}

const title = "示例之旅"

type example struct {
	e     *changes.Engine
	req   changes.Request
	start time.Time
	owner string
	peer  string
	guest string
	items map[int]core.Data
}

func developer(ctx context.Context, accounts Accounts, name string) (core.Actor, error) {
	p, err := (identity.Dev{}).Identify(ctx, name, "")
	if err != nil {
		return core.Actor{}, err
	}
	return accounts.DevelopmentAccount(ctx, p)
}

// Seed leaves any existing example and the user's edits alone.
func Seed(ctx context.Context, e *changes.Engine, accounts Accounts, now time.Time) (bool, error) {
	zone, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		return false, diagnostic.At("sample", "load timezone", err)
	}
	owner, err := developer(ctx, accounts, "阿树")
	if err != nil {
		return false, diagnostic.At("sample", "resolve first account", err)
	}
	found := false
	err = e.Books(ctx, owner, false, func(v *changes.View) error {
		if v.Book().Data.String("title") == title {
			found = true
		}
		return nil
	})
	if err != nil || found {
		return false, diagnostic.At("sample", "check existing example", err)
	}
	peer, err := developer(ctx, accounts, "小禾")
	if err != nil {
		return false, diagnostic.At("sample", "resolve second account", err)
	}
	x := example{e: e, req: changes.Request{Actor: owner}, start: now.In(zone), items: map[int]core.Data{}}
	if err = x.open(ctx, peer); err != nil {
		return false, diagnostic.At("sample", "create example", err)
	}
	for n := range 5 {
		if err = x.day(ctx, n); err != nil {
			return false, diagnostic.At("sample", "populate timeline", err)
		}
	}
	if err = x.ledger(ctx, peer); err != nil {
		return false, diagnostic.At("sample", "populate ledger", err)
	}
	return true, nil
}

func (x example) date(offset int) string { return x.start.AddDate(0, 0, offset).Format(time.DateOnly) }

func (x example) write(ctx context.Context, c changes.Command) (core.Data, error) {
	res, err := x.e.Execute(ctx, x.req, c)
	if err != nil {
		return nil, diagnostic.At("sample", c.Name, err)
	}
	if res.GroupID == "" {
		return nil, diagnostic.At("sample", "verify change group", fs.ErrInvalid)
	}
	return core.Object(res.Body), nil
}

func (x *example) open(ctx context.Context, peer core.Actor) error {
	b, err := x.write(ctx, changes.Command{Name: "createBook", Input: core.Data{
		"title": title, "start_date": x.date(0), "end_date": x.date(4), "timezone": "Asia/Tokyo",
		"local_currency": "JPY", "settle_currency": "CNY", "member_names": []string{"小禾", "团团"},
	}})
	if err != nil {
		return err
	}
	x.req.BookID = b.String("id")
	// Reserve names in the same order as sampleLedger.ts. Remainders
	// must go to the same people even if a name is claimed later.
	if err = x.e.Read(ctx, x.req.Actor, x.req.BookID, func(v *changes.View) error {
		x.owner = v.Actor.MemberID
		for _, m := range v.List("member") {
			switch m.Data.String("name") {
			case "小禾":
				x.peer = m.ID
			case "团团":
				x.guest = m.ID
			}
		}
		if x.peer == "" || x.guest == "" {
			return diagnostic.At("sample", "find unclaimed members", fs.ErrNotExist)
		}
		return nil
	}); err != nil {
		return err
	}
	inv, err := x.write(ctx, changes.Command{Name: "setInvite", Input: core.Data{"enabled": true}})
	if err != nil {
		return err
	}
	_, token, _ := strings.Cut(inv.String("url"), "/join/")
	_, joinErr := x.e.Execute(ctx, changes.Request{Actor: peer}, changes.Command{Name: "acceptInvite", Target: companions.Digest(token), Input: core.Data{"member_id": x.peer}})
	_, closeErr := x.write(ctx, changes.Command{Name: "setInvite", Input: core.Data{"enabled": false}})
	if joinErr != nil || closeErr != nil {
		return errors.Join(joinErr, closeErr)
	}
	return nil
}

func (x example) day(ctx context.Context, n int) error {
	city := "雾川"
	if n >= 2 {
		city = "星原"
	}
	date := x.date(n)
	_, err := x.write(ctx, changes.Command{Name: "patchDay", Target: date, Version: new(int64), Input: core.Data{"city": city, "title": fmt.Sprintf("%s · %02d", city, n+1)}})
	if err != nil {
		return err
	}
	var previous string
	for i := range 4 {
		item, e := x.write(ctx, changes.Command{Name: "createItem", Input: x.item(n, i, city)})
		if e != nil {
			return e
		}
		x.items[4*n+i+1] = item
		if booking := item.String("booking_id"); booking != "" {
			if e = x.booking(ctx, booking, n); e != nil {
				return e
			}
		}
		if i == 1 {
			leg := core.Data{
				"date": date, "from_item_id": previous, "to_item_id": item.String("id"), "mode": "walk", "minutes": 15,
			}
			if n == 2 {
				leg["mode"], leg["minutes"] = "bus", 35
				leg["cost"], leg["cost_per_person"] = yen(600), true
			}
			_, e = x.write(ctx, changes.Command{Name: "upsertLeg", Input: leg})
			if e != nil {
				return e
			}
		}
		previous = item.String("id")
	}
	return nil
}

func (x example) booking(ctx context.Context, id string, n int) error {
	version := int64(1)
	c := changes.Command{Name: "patchBooking", Target: id, Version: &version, Input: core.Data{"due_date": x.date(n)}}
	if n == 0 || n == 1 {
		amount := 36000
		if n == 1 {
			amount = 4500
		}
		c.Input = core.Data{"status": "booked", "assignee_member_id": x.peer, "free_cancel_until": x.date(1), "paid": core.Data{"currency": "JPY", "amount": amount}}
	}
	_, err := x.write(ctx, c)
	return err
}

func (x example) item(n, i int, city string) core.Data {
	d := core.Data{"title": fmt.Sprintf("%s · %02d", city, 4*n+i+1), "date": x.date(n), "type": "sight", "place": core.Data{"name": city}}
	switch i {
	case 0:
		d["time"] = core.Data{"kind": "exact", "start": "09:00"}
		if n == 1 {
			d["needs_booking"] = true
		}
		if n == 2 {
			d["type"], d["needs_booking"] = "transport", true
			d["transport"] = core.Data{"from": "雾川", "to": "星原", "service": "星原", "pax": 3, "depart_time": "09:00", "arrive_time": "10:00"}
		}
	case 1:
		d["time"] = core.Data{"kind": "range", "start": "11:00", "end": "12:00"}
		d["type"] = "food"
		d["needs_booking"] = n == 3
	case 2:
		d["time"] = core.Data{"kind": "period", "label": "PM"}
		d["participant_ids"] = []string{x.guest}
	case 3:
		if n == 2 {
			d["estimate"] = core.Data{"currency": "JPY", "min": 42000, "max": 48000}
		}
		if n == 0 || n == 2 {
			d["type"], d["needs_booking"] = "stay", true
			d["stay"] = core.Data{"check_in_date": x.date(n), "check_out_date": x.date(n + 2), "guests": 3}
		}
	}
	return d
}
