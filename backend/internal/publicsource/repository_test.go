package publicsource

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func insertUser(t *testing.T, db *sql.DB, clerkID string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO users (clerk_user_id) VALUES ($1) RETURNING id`, clerkID,
	).Scan(&id); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func insertSource(t *testing.T, db *sql.DB, ownerID int, name, status string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(
		`INSERT INTO public_sources (name, owner_user_id, status) VALUES ($1, $2, $3) RETURNING id`,
		name, ownerID, status,
	).Scan(&id); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	return id
}

func summarize(ss []PublicSource) string {
	var out []string
	for _, s := range ss {
		out = append(out, s.Name+":"+s.Status)
	}
	return strings.Join(out, ",")
}

func TestListVisible(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := insertUser(t, db, "owner")
	other := insertUser(t, db, "other")

	insertSource(t, db, owner, "jmac", "published")
	insertSource(t, db, owner, "piper", "published")
	insertSource(t, db, owner, "wip", "draft")
	insertSource(t, db, other, "mine-draft", "draft")

	cases := []struct {
		name   string
		caller int
		want   string
	}{
		{"anonymous sees published only", 0, "jmac:published,piper:published"},
		{"other user sees published plus their own draft", other, "jmac:published,mine-draft:draft,piper:published"},
		{"owner sees published plus their own draft", owner, "jmac:published,piper:published,wip:draft"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.ListVisible(tc.caller)
			if err != nil {
				t.Fatalf("ListVisible: %v", err)
			}
			if s := summarize(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}
