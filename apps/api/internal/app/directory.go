package app

import (
	"context"
	"strings"

	"github.com/moeidsaleem/preflight/apps/api/internal/domain/approval"
)

type User struct {
	ID           string
	Email        string
	Name         string
	Title        string
	ManagerID    string
	DepartmentID string
	SiteID       string
	Roles        []string
	Active       bool
	Locale       string
	ExternalID   string
}

func (u User) Handle() string {
	if i := strings.IndexByte(u.Email, '@'); i > 0 {
		return u.Email[:i]
	}
	return u.Email
}

func (u User) Has(role string) bool {
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}

func (u User) Person() approval.Person {
	return approval.Person{ID: u.ID, Name: u.Name, ManagerID: u.ManagerID, Roles: u.Roles}
}

const userCols = `id::text, email, display_name, title, COALESCE(manager_id::text,''), COALESCE(department_id::text,''),
 COALESCE(site_id::text,''), roles, active, locale, COALESCE(external_id,'')`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Email, &u.Name, &u.Title, &u.ManagerID, &u.DepartmentID, &u.SiteID, &u.Roles, &u.Active, &u.Locale, &u.ExternalID)
	return u, err
}

func (a *App) UserByID(ctx context.Context, id string) (User, error) {
	if !validUUID(id) {
		return User{}, NotFound("person")
	}
	u, err := scanUser(a.Q(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
	if isNoRows(err) {
		return User{}, NotFound("person")
	}
	return u, err
}

func (a *App) UserByEmail(ctx context.Context, email string) (User, error) {
	u, err := scanUser(a.Q(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE lower(email)=lower($1)`, email))
	if isNoRows(err) {
		return User{}, NotFound("person")
	}
	return u, err
}

// Snapshot is the whole directory in memory (about 120 people). It implements approval.Directory.
type Snapshot struct {
	Users map[string]User
}

func (a *App) Snapshot(ctx context.Context) (*Snapshot, error) {
	rows, err := a.Q(ctx).Query(ctx, `SELECT `+userCols+` FROM users`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	s := &Snapshot{Users: map[string]User{}}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		s.Users[u.ID] = u
	}
	return s, rows.Err()
}

// ManagerOf is the nearest active manager above id: leavers are skipped, so work never lands on a deprovisioned account.
func (s *Snapshot) ManagerOf(id string) (approval.Person, bool) {
	cur, ok := s.Users[id]
	for i := 0; ok && i < 20; i++ {
		m, found := s.Users[cur.ManagerID]
		if cur.ManagerID == "" || !found {
			return approval.Person{}, false
		}
		if m.Active {
			return m.Person(), true
		}
		cur = m
	}
	return approval.Person{}, false
}

func (s *Snapshot) Chain(id string) []string {
	var out []string
	cur := s.Users[id]
	for i := 0; i < 20 && cur.ManagerID != ""; i++ {
		out = append(out, cur.ManagerID)
		cur = s.Users[cur.ManagerID]
	}
	return out
}

// First returns the first active user holding role, preferring those that also hold prefer.
func (s *Snapshot) First(role string, prefer ...string) (User, bool) {
	var best User
	found := false
	for _, u := range s.Users {
		if !u.Active || !u.Has(role) {
			continue
		}
		better := !found
		if found {
			score := func(x User) int {
				n := 0
				for _, p := range prefer {
					if x.Has(p) {
						n++
					}
				}
				return n
			}
			better = score(u) > score(best) || (score(u) == score(best) && u.Email < best.Email)
		}
		if better {
			best, found = u, true
		}
	}
	return best, found
}

func (s *Snapshot) Ref(id string) UserRef {
	u := s.Users[id]
	return UserRef{ID: u.ID, DisplayName: u.Name, Title: u.Title}
}

// UserRef is components/schemas/UserRef.
type UserRef struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	Title       string `json:"title,omitempty"`
}
