// Package revision decides what a change to an approved request means and fingerprints content.
package revision

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/money"
)

type Class string

const (
	Unchanged Class = "unchanged"
	Decreased Class = "decrease"
	Increased Class = "increase"
)

// Classify compares total commitment in USD at the rate locked at approval, so exchange noise never counts as a change.
// There is no tolerance: one cent more is an increase.
func Classify(approvedTotalUSD, newTotalUSD int64) (Class, int64) {
	if approvedTotalUSD <= 0 {
		return Increased, 0
	}
	switch {
	case newTotalUSD == approvedTotalUSD:
		return Unchanged, 0
	case newTotalUSD < approvedTotalUSD:
		return Decreased, money.BasisPointsChange(approvedTotalUSD, newTotalUSD)
	}
	return Increased, money.BasisPointsChange(approvedTotalUSD, newTotalUSD)
}

// Content is what an approver sees and approves. Its hash is stored with every approval.
type Content struct {
	Title         string `json:"title"`
	Description   string `json:"description"`
	Vendor        string `json:"vendor"`
	AmountMinor   int64  `json:"amount_minor"`
	Currency      string `json:"currency"`
	PerMonth      bool   `json:"amount_is_per_month"`
	TermMonths    int    `json:"term_months"`
	FxRate        string `json:"fx_rate"`
	TotalUSDMinor int64  `json:"total_usd_minor"`
	NoQuoteReason string `json:"no_quote_reason"`
	QuoteID       string `json:"quote_attachment_id"`
	CategoryID    string `json:"category_id"`
	ProjectID     string `json:"project_id"`
}

func Hash(c Content) string {
	b, _ := json.Marshal(c) // struct field order is stable
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// ETag is the If-Match value for a request version.
func ETag(version int) string { return strconv.Itoa(version) }
