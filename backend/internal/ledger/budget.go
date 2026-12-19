package ledger

import (
	"io/fs"
	"maps"
	"slices"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/model"
)

type line struct {
	low, high, actual sum
	known             bool
}

func (l *line) estimate(low, high int64) {
	l.known = true
	l.low.add(low)
	l.high.add(high)
}
func (l *line) render(cur string) (core.Data, error) {
	actual, err := l.actual.checked()
	if err != nil {
		return nil, err
	}
	out := core.Data{"estimate": nil, "actual": money(actual, cur)}
	if l.known {
		low, e := l.low.checked()
		if e != nil {
			return nil, e
		}
		high, e := l.high.checked()
		if e != nil {
			return nil, e
		}
		out["estimate"] = core.Data{"min": low, "max": high, "currency": cur}
	}
	return out, nil
}

type lines map[string]*line

func (m lines) at(key string) *line {
	if m[key] == nil {
		m[key] = &line{}
	}
	return m[key]
}
func (m lines) render(key, cur string, order []string) ([]core.Data, error) {
	out := make([]core.Data, 0, len(order))
	for _, k := range order {
		d, err := m.at(k).render(cur)
		if err != nil {
			return nil, err
		}
		d[key] = k
		out = append(out, d)
	}
	return out, nil
}

type budget struct {
	total                 line
	day, member, category lines
	in                    calc.Input
	active                []string
	categories            []string
}

func (b *budget) targets(d core.Data, category string) []*line {
	if b.category[category] == nil {
		b.categories = append(b.categories, category)
	}
	return []*line{&b.total, b.day.at(d.String("date")), b.category.at(category)}
}
func (b *budget) addEstimate(r core.Record) error {
	d := r.Data
	price := core.Object(d["estimate"])
	category := d.String("type")
	each := d.Bool("estimate_per_person")
	ids := b.active
	if r.Kind == "leg" {
		cost := core.Object(d["cost"])
		if cost == nil {
			return nil
		}
		price = core.Data{"currency": cost["currency"], "min": cost["amount"], "max": cost["amount"]}
		category = "transport"
		each = d.Bool("cost_per_person")
	} else if people, ok := d["participant_ids"].([]any); ok && len(people) > 0 {
		ids = make([]string, len(people))
		for i, p := range people {
			ids[i], _ = p.(string)
		}
	}
	if price == nil {
		return nil
	}
	// Each endpoint of the range is converted once, before multiplying
	// per-person values or distributing a fixed total in participant order.
	endpoint := func(key string) (*calc.Money, error) {
		amount, ok := core.Int64(price[key])
		if !ok {
			return nil, diagnostic.At("ledger", "read estimate", fs.ErrInvalid)
		}
		return calc.Convert(calc.Money{Amount: amount, Currency: price.String("currency")}, b.in.Settle, b.in.Rates)
	}
	low, err := endpoint("min")
	if err != nil || low == nil {
		return err
	}
	high, err := endpoint("max")
	if err != nil || high == nil {
		return err
	}
	targets := b.targets(d, category)
	if each {
		for _, id := range ids {
			for _, target := range targets {
				target.estimate(low.Amount, high.Amount)
			}
			b.member.at(id).estimate(low.Amount, high.Amount)
		}
		return nil
	}
	for _, target := range targets {
		target.estimate(low.Amount, high.Amount)
	}
	weights := make([]int64, len(ids))
	for i := range weights {
		weights[i] = 1
	}
	lows, highs := calc.Allocate(low.Amount, weights), calc.Allocate(high.Amount, weights)
	for i, id := range ids {
		b.member.at(id).estimate(lows[i], highs[i])
	}
	return nil
}
func (b *budget) addActual(r core.Record) error {
	if r.PrivateTo != "" {
		return nil
	}
	e := model.Expense(r.Data)
	if e.Split.Mode == "personal" {
		return nil
	}
	cost, err := calc.Effective(e, b.in.Settle, b.in.Rates)
	if err != nil || cost == nil {
		return err
	}
	for _, target := range b.targets(r.Data, r.Data.String("category")) {
		target.actual.add(cost.Amount)
	}
	for id, n := range calc.OwedShares(e, cost.Amount, b.in.Members, b.active) {
		b.member.at(id).actual.add(n)
	}
	return nil
}

// Budget includes empty trip days and may add purchase dates outside the trip.
// Personal spending never appears in a shared subtotal.
func Budget(v *changes.View) (core.Data, error) {
	data := v.Book().Data
	first, err := time.Parse(time.DateOnly, data.String("start_date"))
	last, lastErr := time.Parse(time.DateOnly, data.String("end_date"))
	if err != nil || lastErr != nil || first.After(last) || last.After(first.AddDate(0, 0, 365)) {
		return nil, diagnostic.At("ledger", "read budget dates", fs.ErrInvalid)
	}
	b := budget{day: lines{}, member: lines{}, category: lines{}, in: calc.Input{Members: model.Members(v), Settle: data.String("settle_currency"), Rates: model.Rates(v)}}
	b.active = model.Active(b.in.Members)
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		b.day.at(d.Format(time.DateOnly))
	}
	for _, kind := range []string{"item", "leg"} {
		for _, r := range v.List(kind) {
			if err = b.addEstimate(r); err != nil {
				return nil, err
			}
		}
	}
	for _, r := range v.List("expense") {
		if err = b.addActual(r); err != nil {
			return nil, err
		}
	}
	cur := b.in.Settle
	total, err := b.total.render(cur)
	if err != nil {
		return nil, err
	}
	out := core.Data{"total": total}
	members := make([]string, len(b.in.Members))
	for i, m := range b.in.Members {
		members[i] = m.ID
	}
	for _, axis := range []struct {
		field, key string
		data       lines
		order      []string
	}{
		{"by_day", "date", b.day, slices.Sorted(maps.Keys(b.day))},
		{"by_category", "category", b.category, b.categories},
		{"by_member", "member_id", b.member, members},
	} {
		out[axis.field], err = axis.data.render(axis.key, cur, axis.order)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}
