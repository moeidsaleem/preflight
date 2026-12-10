// Package policy holds the versioned approval policy. A request records the version it was routed under.
package policy

import "time"

// Config mirrors components/schemas/PolicyConfig in the OpenAPI contract and the jsonb in policies.config.
type Config struct {
	COOThresholdUSDMinor    int64 `json:"coo_threshold_usd_minor"`
	TravelThresholdUSDMinor int64 `json:"travel_threshold_usd_minor"`
	SplitWindowDays         int   `json:"split_window_days"`
	ReminderHours           int   `json:"reminder_hours"`
	EscalationHours         int   `json:"escalation_hours"`
	HoldToConfirmUSDMinor   int64 `json:"hold_to_confirm_usd_minor"`
	QuoteRequired           bool  `json:"quote_required"`
	// DelegateCapUSDMinor: a commitment above this is not delegated. It waits for the approver (for the COO, the
	// Head of Finance may also decide it while the COO is away).
	DelegateCapUSDMinor int64 `json:"delegate_cap_usd_minor"`
}

type Policy struct {
	Version       int
	EffectiveFrom time.Time
	Config        Config
}

// Defaults: 5,000 USD in general and 2,000 USD for travel (both pending the authority matrix), 25,000 USD delegate cap.
// A new policy version changes any of them; requests already submitted keep their own version.
func Defaults() Config {
	return Config{
		COOThresholdUSDMinor:    500_000,
		TravelThresholdUSDMinor: 200_000,
		SplitWindowDays:         30,
		ReminderHours:           24,
		EscalationHours:         48,
		HoldToConfirmUSDMinor:   500_000,
		QuoteRequired:           true,
		DelegateCapUSDMinor:     2_500_000,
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
	d := Defaults()
	if c.DelegateCapUSDMinor == 0 {
		c.DelegateCapUSDMinor = d.DelegateCapUSDMinor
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
	if c.DelegateCapUSDMinor < 0 {
		p = append(p, "Delegate cap must be above zero")
	}
	return p
}
