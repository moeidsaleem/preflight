package access_test

import (
	"testing"

	. "github.com/moeidsaleem/preflight/apps/api/internal/domain/access"
)

func TestCanView(t *testing.T) {
	sub := Subject{RequesterID: "lucas", ManagerChain: []string{"amara", "priya", "nadia"}, DeptHeadID: "priya", ApproverIDs: []string{"amara", "daniel"}}
	sens := sub
	sens.Sensitive = true
	cases := []struct {
		name string
		v    Viewer
		s    Subject
		want bool
	}{
		{"requester sees own", Viewer{ID: "lucas"}, sub, true},
		{"manager sees team", Viewer{ID: "amara", Roles: []string{"manager"}}, sub, true},
		{"manager's manager sees the line below", Viewer{ID: "priya"}, sub, true},
		{"Nadia: heads see their own department", Viewer{ID: "joseph", Roles: []string{"dept_head"}}, Subject{RequesterID: "x", DeptHeadID: "joseph"}, true},
		{"a head of another department does not", Viewer{ID: "joseph", Roles: []string{"dept_head"}}, sub, false},
		{"COO sees everything", Viewer{ID: "nadia", Roles: []string{"coo"}}, Subject{RequesterID: "x"}, true},
		{"Finance sees everything", Viewer{ID: "tom", Roles: []string{"finance"}}, Subject{RequesterID: "x"}, true},
		{"admin sees everything not sensitive", Viewer{ID: "karim", Roles: []string{"admin"}}, Subject{RequesterID: "x"}, true},
		{"a colleague sees nothing", Viewer{ID: "grace"}, sub, false},
		{"an approver on the route sees it", Viewer{ID: "daniel", Roles: []string{"it_approver"}}, sub, true},
		{"sensitive: requester still sees it", Viewer{ID: "lucas"}, sens, true},
		{"sensitive: approver sees it", Viewer{ID: "daniel"}, sens, true},
		{"sensitive: Finance sees it", Viewer{ID: "tom", Roles: []string{"finance"}}, sens, true},
		{"sensitive: COO sees it", Viewer{ID: "nadia", Roles: []string{"coo"}}, sens, true},
		{"sensitive: manager in the line does not", Viewer{ID: "priya", Roles: []string{"manager"}}, sens, false},
		{"sensitive: department head does not", Viewer{ID: "priya", Roles: []string{"dept_head"}}, sens, false},
		{"sensitive: admin does not", Viewer{ID: "karim", Roles: []string{"admin"}}, sens, false},
		{"sensitive: auditor does not read the content", Viewer{ID: "elena", Roles: []string{"auditor"}}, sens, false},
		{"a draft is private even from the COO", Viewer{ID: "nadia", Roles: []string{"coo"}}, Subject{RequesterID: "lucas", Draft: true}, false},
		{"the author sees their own draft", Viewer{ID: "lucas"}, Subject{RequesterID: "lucas", Draft: true}, true},
		{"auditor reads ordinary requests", Viewer{ID: "elena", Roles: []string{"auditor"}}, sub, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := CanView(c.v, c.s); got != c.want {
				t.Fatalf("got %v want %v", got, c.want)
			}
		})
	}
}
