// Package rules holds the published, dated country information used by hints.
package rules

import (
	_ "embed"
	"encoding/json"

	"github.com/Nanako1900/TravelPaper/backend/internal/ledger/calc"
)

//go:embed jp.json
var japan []byte

// TaxRefund describes the threshold, deadline and customs requirements.
type TaxRefund struct {
	EffectiveFrom      string     `json:"effective_from"`
	Threshold          calc.Money `json:"threshold"`
	LeaveWithinDays    int        `json:"leave_within_days"`
	BeforeBaggageCheck bool       `json:"before_baggage_check"`
	GoodsRequired      bool       `json:"goods_required"`
	Methods            []string   `json:"methods"`
}

// Country identifies the verification date and sources for country rules.
type Country struct {
	Country    string        `json:"country"`
	VerifiedAt string        `json:"verified_at"`
	TaxRefund  TaxRefund     `json:"tax_refund"`
	Booking    []BookingRule `json:"booking"`
	Sources    []string      `json:"sources"`
}

// Japan decodes a fresh copy so callers cannot edit the shared source.
func Japan() Country {
	var r Country
	if err := json.Unmarshal(japan, &r); err != nil {
		panic("invalid country information")
	}
	return r
}
