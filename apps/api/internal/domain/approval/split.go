package approval

import (
	"strings"
	"time"
)

// Prior is an earlier request that may be one half of a split purchase.
type Prior struct {
	ID            string
	RequesterID   string
	Vendor        string
	CategoryID    string
	ProjectID     string
	TotalUSDMinor int64
	SubmittedAt   time.Time
	Live          bool // not rejected, withdrawn or cancelled
}

type SplitInput struct {
	RequesterID   string
	Vendor        string
	CategoryID    string
	ProjectID     string
	TotalUSDMinor int64
	At            time.Time
	ThresholdUSD  int64
	WindowDays    int
	History       []Prior
}

// DetectSplit flags a request that looks like part of one purchase cut into pieces to stay under the COO threshold:
// same requester and category, same vendor or project, inside the window, each piece under the threshold,
// together at or over it.
func DetectSplit(in SplitInput) (bool, []string) {
	if in.TotalUSDMinor >= in.ThresholdUSD {
		return false, nil // already over: the COO sees it anyway
	}
	window := time.Duration(in.WindowDays) * 24 * time.Hour
	sum := in.TotalUSDMinor
	var related []string
	for _, p := range in.History {
		if !p.Live || p.RequesterID != in.RequesterID || p.CategoryID != in.CategoryID {
			continue
		}
		if p.TotalUSDMinor >= in.ThresholdUSD {
			continue
		}
		d := in.At.Sub(p.SubmittedAt)
		if d < 0 {
			d = -d
		}
		if d > window {
			continue
		}
		sameVendor := in.Vendor != "" && strings.EqualFold(strings.TrimSpace(in.Vendor), strings.TrimSpace(p.Vendor))
		sameProject := in.ProjectID != "" && in.ProjectID == p.ProjectID
		if !sameVendor && !sameProject {
			continue
		}
		sum += p.TotalUSDMinor
		related = append(related, p.ID)
	}
	return len(related) > 0 && sum >= in.ThresholdUSD, related
}
