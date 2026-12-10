// Package access holds the visibility rules from the call: own; manager sees the team; the head sees the department;
// COO, Finance and Admin see everything; a request marked sensitive narrows to the requester, its approvers, Finance and the COO.
package access

import "slices"

type Viewer struct {
	ID    string
	Roles []string
}

func (v Viewer) Has(role string) bool { return slices.Contains(v.Roles, role) }

type Subject struct {
	RequesterID  string
	OwnerID      string // after a leaver handover: acts as the requester
	Sensitive    bool
	Draft        bool     // a draft is private to the person writing it
	ManagerChain []string // everyone above the requester in the reporting line
	DeptHeadID   string
	ApproverIDs  []string // approvers on any step of any revision
	// CoverIDs may decide a waiting step in an approver's place right now (cover or escalation), and only they.
	CoverIDs []string
}

// CanView applies the rules. Auditors read everything that is not sensitive; for sensitive requests they see the
// audit trail (who, what, when) but not the content (see AuditContentVisible).
func CanView(v Viewer, s Subject) bool {
	if v.ID == s.RequesterID || (s.OwnerID != "" && v.ID == s.OwnerID) {
		return true
	}
	if s.Draft {
		return false
	}
	if slices.Contains(s.ApproverIDs, v.ID) || slices.Contains(s.CoverIDs, v.ID) {
		return true
	}
	if v.Has("finance") || v.Has("coo") {
		return true
	}
	if s.Sensitive {
		return false
	}
	if v.Has("admin") || v.Has("auditor") {
		return true
	}
	if slices.Contains(s.ManagerChain, v.ID) {
		return true
	}
	return s.DeptHeadID != "" && s.DeptHeadID == v.ID
}

// SeesAll reports whether the viewer's role reaches every non-sensitive request.
func SeesAll(v Viewer) bool {
	return v.Has("coo") || v.Has("finance") || v.Has("admin") || v.Has("auditor")
}

// SeesSensitiveAll reports whether the viewer may read sensitive requests they are not part of.
func SeesSensitiveAll(v Viewer) bool { return v.Has("coo") || v.Has("finance") }

// AuditContentVisible says whether audit rows for a request show their detail (titles, amounts, reasons).
// Cover never opens a restricted request's audit detail: reading it there would leave no record.
func AuditContentVisible(v Viewer, s Subject) bool {
	s.CoverIDs = nil
	return CanView(v, s)
}
