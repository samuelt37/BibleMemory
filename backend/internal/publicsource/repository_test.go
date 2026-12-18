package publicsource

import (
	"database/sql"
	"errors"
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
	owner := tsUser(t, db, "owner")
	other := tsUser(t, db, "other")

	jmac := tsSource(t, db, owner, "jmac")
	piper := tsSource(t, db, owner, "piper")
	tsLive(t, db, tsNote(t, db, owner, "a"), jmac)
	tsLive(t, db, tsNote(t, db, owner, "b"), piper)
	tsSource(t, db, owner, "wip")        // no live notes: owner only
	tsSource(t, db, other, "mine-draft") // no live notes: other's own only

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

func tsUser(t *testing.T, db *sql.DB, clerkID string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`INSERT INTO users (clerk_user_id) VALUES ($1) RETURNING id`, clerkID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func tsNote(t *testing.T, db *sql.DB, userID int, name string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`INSERT INTO notes (user_id, filename) VALUES ($1, $2) RETURNING id`, userID, name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func tsSource(t *testing.T, db *sql.DB, ownerID int, name string) int {
	t.Helper()
	var id int
	if err := db.QueryRow(`INSERT INTO public_sources (name, owner_user_id) VALUES ($1, $2) RETURNING id`, name, ownerID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func tsLive(t *testing.T, db *sql.DB, noteID, sourceID int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO public_source_notes (source_id, note_id, published_at) VALUES ($1, $2, now())`, sourceID, noteID); err != nil {
		t.Fatal(err)
	}
}

func tsPending(t *testing.T, db *sql.DB, noteID, sourceID int) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO public_source_notes (source_id, note_id) VALUES ($1, $2)`, sourceID, noteID); err != nil {
		t.Fatal(err)
	}
}

func tsCount(t *testing.T, db *sql.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func tsByName(list []PublicSource) map[string]PublicSource {
	out := map[string]PublicSource{}
	for _, s := range list {
		out[s.Name] = s
	}
	return out
}

func TestListVisible_StatusIsDerivedFromNotes(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner")
	me := tsUser(t, db, "me")

	live := tsSource(t, db, owner, "live")
	staged := tsSource(t, db, owner, "staged")
	tsSource(t, db, owner, "empty")
	mixed := tsSource(t, db, owner, "mixed")
	tsLive(t, db, tsNote(t, db, owner, "a"), live)
	tsPending(t, db, tsNote(t, db, owner, "b"), staged)
	tsLive(t, db, tsNote(t, db, owner, "c"), mixed)
	tsPending(t, db, tsNote(t, db, owner, "d"), mixed)

	for _, caller := range []struct {
		name string
		id   int
	}{{"other user", me}, {"anonymous", 0}} {
		t.Run(caller.name+" sees only sources with a live note", func(t *testing.T) {
			got, err := repo.ListVisible(caller.id)
			if err != nil {
				t.Fatal(err)
			}
			by := tsByName(got)
			if len(by) != 2 || by["live"].Status != "published" || by["mixed"].Status != "published" {
				t.Fatalf("got %+v, want live and mixed, both published", got)
			}
			if by["mixed"].Owned || by["mixed"].PendingCount != 0 {
				t.Errorf("a reader must not see ownership or pending counts: %+v", by["mixed"])
			}
		})
	}

	t.Run("owner sees all their sources with state and pending counts", func(t *testing.T) {
		got, err := repo.ListVisible(owner)
		if err != nil {
			t.Fatal(err)
		}
		by := tsByName(got)
		want := map[string]struct {
			status  string
			pending int
		}{
			"live":   {"published", 0},
			"staged": {"draft", 1},
			"empty":  {"draft", 0},
			"mixed":  {"published", 1},
		}
		if len(by) != len(want) {
			t.Fatalf("got %+v, want 4 sources", got)
		}
		for name, w := range want {
			if s := by[name]; !s.Owned || s.Status != w.status || s.PendingCount != w.pending {
				t.Errorf("%s: got %+v, want owned, %s, %d pending", name, s, w.status, w.pending)
			}
		}
	})
}

func TestCreate(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner")
	other := tsUser(t, db, "other")

	got, err := repo.Create(owner, "  Piper  ")
	if err != nil || got == nil || got.Name != "Piper" || !got.Owned || got.Status != "draft" {
		t.Fatalf("got %+v err=%v, want a trimmed, owned draft source", got, err)
	}
	if list, _ := repo.ListVisible(owner); len(list) != 1 {
		t.Errorf("owner should see the new source, got %+v", list)
	}
	if list, _ := repo.ListVisible(other); len(list) != 0 {
		t.Errorf("others must not see an empty source, got %+v", list)
	}
	if _, err := repo.Create(owner, "   "); !errors.Is(err, ErrInvalidName) {
		t.Errorf("blank name: err=%v, want ErrInvalidName", err)
	}
}

func TestPublishAndUnpublish(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner")
	other := tsUser(t, db, "other")
	src := tsSource(t, db, owner, "jmac")
	tsLive(t, db, tsNote(t, db, owner, "a"), src)
	tsPending(t, db, tsNote(t, db, owner, "b"), src)
	tsPending(t, db, tsNote(t, db, owner, "c"), src)

	pending := func() int {
		return tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE source_id = $1 AND published_at IS NULL`, src)
	}

	if _, err := repo.Publish(other, src); !errors.Is(err, ErrForbidden) {
		t.Errorf("non-owner publish: err=%v, want ErrForbidden", err)
	}
	if _, err := repo.Publish(owner, src+999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing source: err=%v, want ErrNotFound", err)
	}
	if pending() != 2 {
		t.Fatal("failed publishes must change nothing")
	}

	if n, err := repo.Publish(owner, src); err != nil || n != 2 {
		t.Fatalf("publish: n=%d err=%v, want 2 newly published", n, err)
	}
	if pending() != 0 {
		t.Error("everything should be live after publishing")
	}
	if n, err := repo.Publish(owner, src); err != nil || n != 0 {
		t.Errorf("publishing twice: n=%d err=%v, want 0", n, err)
	}

	if err := repo.Unpublish(other, src); !errors.Is(err, ErrForbidden) {
		t.Errorf("non-owner unpublish: err=%v, want ErrForbidden", err)
	}
	if err := repo.Unpublish(owner, src); err != nil {
		t.Fatal(err)
	}
	if pending() != 3 {
		t.Error("unpublishing should make every note pending again")
	}
	if list, _ := repo.ListVisible(0); len(list) != 0 {
		t.Errorf("an unpublished source must disappear for readers, got %+v", list)
	}
}

func TestSetNoteSources(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner")
	other := tsUser(t, db, "other")
	note := tsNote(t, db, owner, "n")
	a := tsSource(t, db, owner, "a")
	b := tsSource(t, db, owner, "b")
	theirs := tsSource(t, db, other, "theirs")

	links := func() int { return tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE note_id = $1`, note) }

	if err := repo.SetNoteSources(owner, note, []int{a, b}); err != nil {
		t.Fatal(err)
	}
	if links() != 2 || tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE note_id = $1 AND published_at IS NULL`, note) != 2 {
		t.Fatal("new links should be pending")
	}
	if err := repo.SetNoteSources(owner, note, []int{a, b}); err != nil || links() != 2 {
		t.Fatalf("repeating the same call must change nothing: err=%v links=%d", err, links())
	}

	// a link that is already live stays live; links not in the list are removed
	if _, err := db.Exec(`UPDATE public_source_notes SET published_at = now() WHERE note_id = $1 AND source_id = $2`, note, a); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetNoteSources(owner, note, []int{a}); err != nil {
		t.Fatal(err)
	}
	if links() != 1 || tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE note_id = $1 AND source_id = $2 AND published_at IS NOT NULL`, note, a) != 1 {
		t.Error("source a should stay live and source b should be gone")
	}

	if err := repo.SetNoteSources(owner, note, []int{a, theirs}); !errors.Is(err, ErrForbidden) || links() != 1 {
		t.Errorf("someone else's source: err=%v links=%d, want ErrForbidden and nothing applied", err, links())
	}
	if err := repo.SetNoteSources(other, note, []int{theirs}); !errors.Is(err, ErrNotFound) {
		t.Errorf("someone else's note: err=%v, want ErrNotFound", err)
	}
	if err := repo.SetNoteSources(owner, note, nil); err != nil || links() != 0 {
		t.Errorf("empty list should remove every link: err=%v links=%d", err, links())
	}
}

func TestNoteSources(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner")
	other := tsUser(t, db, "other")
	note := tsNote(t, db, owner, "n")
	a := tsSource(t, db, owner, "a")
	tsSource(t, db, owner, "b")
	tsSource(t, db, other, "theirs")
	tsPending(t, db, note, a)

	got, err := repo.NoteSources(owner, note)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v err=%v, want the owner's two sources only", got, err)
	}
	if got[0].Name != "a" || !got[0].Selected || got[1].Name != "b" || got[1].Selected {
		t.Errorf("got %+v, want a selected and b not", got)
	}
	if _, err := repo.NoteSources(other, note); !errors.Is(err, ErrNotFound) {
		t.Errorf("someone else's note: err=%v, want ErrNotFound", err)
	}
}

func tsGrant(t *testing.T, db *sql.DB, userID int) {
	t.Helper()
	if _, err := db.Exec(`UPDATE users SET can_publish_sources = true WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
}

// tsPublisher is a user who is allowed to create and publish sources.
func tsPublisher(t *testing.T, db *sql.DB, clerkID string) int {
	t.Helper()
	id := tsUser(t, db, clerkID)
	tsGrant(t, db, id)
	return id
}

func TestCanPublish(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	plain := tsUser(t, db, "plain")
	allowed := tsPublisher(t, db, "allowed")

	for name, c := range map[string]struct {
		id   int
		want bool
	}{
		"default is no": {plain, false},
		"granted":       {allowed, true},
		"unknown user":  {999999, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := repo.CanPublish(c.id)
			if err != nil || got != c.want {
				t.Errorf("got %v err=%v, want %v", got, err, c.want)
			}
		})
	}
}

func TestDeleteSource(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)
	owner := tsUser(t, db, "owner") // deleting needs ownership only, no publish permission
	other := tsUser(t, db, "other")
	jmac := tsSource(t, db, owner, "jmac")
	piper := tsSource(t, db, owner, "piper")
	note := tsNote(t, db, owner, "n")
	tsLive(t, db, note, jmac)
	tsLive(t, db, note, piper)

	if err := repo.Delete(other, jmac); !errors.Is(err, ErrForbidden) {
		t.Errorf("non-owner: err=%v, want ErrForbidden", err)
	}
	if err := repo.Delete(owner, jmac+999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing source: err=%v, want ErrNotFound", err)
	}
	if tsCount(t, db, `SELECT count(*) FROM public_sources`) != 2 {
		t.Fatal("failed deletes must remove nothing")
	}

	if err := repo.Delete(owner, jmac); err != nil {
		t.Fatal(err)
	}
	if tsCount(t, db, `SELECT count(*) FROM public_sources WHERE id = $1`, jmac) != 0 {
		t.Error("the source should be gone")
	}
	if tsCount(t, db, `SELECT count(*) FROM notes WHERE id = $1`, note) != 1 {
		t.Error("the note must survive")
	}
	if tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE source_id = $1`, jmac) != 0 {
		t.Error("its links should be gone")
	}
	if tsCount(t, db, `SELECT count(*) FROM public_source_notes WHERE note_id = $1 AND source_id = $2 AND published_at IS NOT NULL`, note, piper) != 1 {
		t.Error("the note must stay live in its other source")
	}
}
