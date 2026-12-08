// Package policy holds the versioned approval policy. A request records the version it was routed under.
package policy

import "time"

// Config mirrors components/schemas/PolicyConfig in the OpenAPI contract and the jsonb in policies.config.
type Config struct {
	COOThresholdUSDMinor    int64 `json:"coo_threshold_usd_minor"`
	TravelThresholdUSDMinor int64 `json:"travel_threshold_usd_minor"`
	RevisionTolerancePct    int   `json:"revision_tolerance_pct"`
	SplitWindowDays         int   `json:"split_window_days"`
	ReminderHours           int   `json:"reminder_hours"`
	EscalationHours         int   `json:"escalation_hours"`
	HoldToConfirmUSDMinor   int64 `json:"hold_to_confirm_usd_minor"`
	QuoteRequired           bool  `json:"quote_required"`
}

type Policy struct {
	Version       int
	EffectiveFrom time.Time
	Config        Config
}

// V1 holds the values from the call: "5000, don't quote me", travel differs, everything editable.
func V1() Config {
	return Config{
		COOThresholdUSDMinor:    500_000,
		TravelThresholdUSDMinor: 1_000_000,
		RevisionTolerancePct:    10,
		SplitWindowDays:         30,
		ReminderHours:           24,
		EscalationHours:         48,
		HoldToConfirmUSDMinor:   500_000,
		QuoteRequired:           true,
	}
}

// Threshold is the total-commitment level (USD minor units) at which the COO must approve.
func (c Config) Threshold(isTravel bool) int64 {
	if isTravel {
		return c.TravelThresholdUSDMinor
	}
	return c.COOThresholdUSDMinor
}

func (c Config) Normalize() Config {
	d := V1()
	if c.RevisionTolerancePct < 0 {
		c.RevisionTolerancePct = 0
	}
	if c.SplitWindowDays <= 0 {
		c.SplitWindowDays = d.SplitWindowDays
	}
	if c.ReminderHours < 0 { // zero is allowed: reminders and escalation fire at once, which is how they are tested
		c.ReminderHours = d.ReminderHours
	}
	if c.EscalationHours < 0 {
		c.EscalationHours = d.EscalationHours
	}
	if c.HoldToConfirmUSDMinor <= 0 {
		c.HoldToConfirmUSDMinor = c.COOThresholdUSDMinor
	}
	return c
}

func (c Config) Validate() []string {
	var p []string
	if c.COOThresholdUSDMinor <= 0 {
		p = append(p, "COO threshold must be above zero")
	}
	if c.TravelThresholdUSDMinor <= 0 {
		p = append(p, "Travel threshold must be above zero")
	}
	if c.RevisionTolerancePct < 0 || c.RevisionTolerancePct > 100 {
		p = append(p, "Revision tolerance must be between 0 and 100 percent")
	}
	return p
}
