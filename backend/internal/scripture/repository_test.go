package scripture

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func pgInsertVerse(t *testing.T, db *sql.DB, translation, testament string, bookOrder int, book string, chapter, verse int, text string) {
	t.Helper()
	if _, err := db.Exec(
		`INSERT INTO bible_verses (translation, testament, book_order, book, chapter, verse, text)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		translation, testament, bookOrder, book, chapter, verse, text,
	); err != nil {
		t.Fatalf("insert verse: %v", err)
	}
}

func seedBible(t *testing.T, db *sql.DB) {
	t.Helper()
	// Genesis (book_order 1): chapters 1 and 2
	pgInsertVerse(t, db, "KJV", "Old", 1, "Genesis", 1, 1, "Gen 1:1")
	pgInsertVerse(t, db, "KJV", "Old", 1, "Genesis", 1, 2, "Gen 1:2")
	pgInsertVerse(t, db, "KJV", "Old", 1, "Genesis", 2, 1, "Gen 2:1")
	pgInsertVerse(t, db, "KJV", "Old", 1, "Genesis", 2, 2, "Gen 2:2")
	// Exodus (book_order 2): chapter 1
	pgInsertVerse(t, db, "KJV", "Old", 2, "Exodus", 1, 1, "Exo 1:1")
	pgInsertVerse(t, db, "KJV", "Old", 2, "Exodus", 1, 2, "Exo 1:2")
	// John (book_order 43): chapters 3 and 4
	pgInsertVerse(t, db, "KJV", "New", 43, "John", 3, 16, "John 3:16")
	pgInsertVerse(t, db, "KJV", "New", 43, "John", 3, 17, "John 3:17")
	pgInsertVerse(t, db, "KJV", "New", 43, "John", 4, 1, "John 4:1")
	// Non-KJV verses should stay isolated from KJV-only queries and respect translation filter
	pgInsertVerse(t, db, "ESV", "Old", 1, "Genesis", 3, 1, "ESV Gen 3:1")
	pgInsertVerse(t, db, "ESV", "New", 44, "Acts", 1, 1, "ESV Acts 1:1")
}

func verseLabels(vs []VerseInfo) string {
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = fmt.Sprintf("%s %d:%d", v.Book, v.Chapter, v.Verse)
	}
	return strings.Join(out, ",")
}

func TestRepo_GetBooks_KJVOrderedWithMaxChapters(t *testing.T) {
	db := testutil.NewPG(t)
	seedBible(t, db)
	repo := NewRepository(db)

	books, err := repo.GetBooks()
	if err != nil {
		t.Fatalf("GetBooks: %v", err)
	}
	if len(books) != 3 {
		t.Fatalf("got %d books (%+v), want 3 KJV books", len(books), books)
	}
	want := []BookInfo{
		{ID: 1, Book: "Genesis", Chapters: 2},
		{ID: 2, Book: "Exodus", Chapters: 1},
		{ID: 43, Book: "John", Chapters: 4},
	}
	for i := range want {
		if books[i] != want[i] {
			t.Errorf("books[%d] = %+v, want %+v", i, books[i], want[i])
		}
	}
}

func TestRepo_GetChapters_CountsDistinctKJVChapters(t *testing.T) {
	db := testutil.NewPG(t)
	seedBible(t, db)
	repo := NewRepository(db)

	cases := []struct {
		book string
		want int
	}{
		{"Genesis", 2}, // ESV chapter 3 excluded
		{"Exodus", 1},
		{"John", 2},  // chapters 3 and 4
		{"Acts", 0},  // ESV only
		{"Jude", 0},  // absent
	}
	for _, tc := range cases {
		got, err := repo.GetChapters(tc.book)
		if err != nil {
			t.Fatalf("GetChapters(%q): %v", tc.book, err)
		}
		if got != tc.want {
			t.Errorf("GetChapters(%q) = %d, want %d", tc.book, got, tc.want)
		}
	}
}

func TestRepo_GetScripture_RangesAndOrdering(t *testing.T) {
	db := testutil.NewPG(t)
	seedBible(t, db)
	repo := NewRepository(db)

	ip := func(v int) *int { return &v }

	cases := []struct {
		name  string
		query Query
		want  string
	}{
		{
			name: "book-only range",
			query: Query{
				Translation: "KJV",
				Ranges:      []Range{{Start: Reference{Book: 1}, End: &Reference{Book: 2}}},
			},
			want: "Genesis 1:1,Genesis 1:2,Genesis 2:1,Genesis 2:2,Exodus 1:1,Exodus 1:2",
		},
		{
			name: "single chapter",
			query: Query{
				Translation: "KJV",
				Ranges: []Range{{
					Start: Reference{Book: 1, Chapter: ip(2)},
					End:   &Reference{Book: 1, Chapter: ip(2)},
				}},
			},
			want: "Genesis 2:1,Genesis 2:2",
		},
		{
			name: "cross-book chapter range",
			query: Query{
				Translation: "KJV",
				Ranges: []Range{{
					Start: Reference{Book: 1, Chapter: ip(2)},
					End:   &Reference{Book: 2, Chapter: ip(1)},
				}},
			},
			want: "Genesis 2:1,Genesis 2:2,Exodus 1:1,Exodus 1:2",
		},
		{
			name: "cross-chapter verse range",
			query: Query{
				Translation: "KJV",
				Ranges: []Range{{
					Start: Reference{Book: 1, Chapter: ip(1), Verse: ip(2)},
					End:   &Reference{Book: 1, Chapter: ip(2), Verse: ip(1)},
				}},
			},
			want: "Genesis 1:2,Genesis 2:1",
		},
		{
			name: "cross-book verse range",
			query: Query{
				Translation: "KJV",
				Ranges: []Range{{
					Start: Reference{Book: 1, Chapter: ip(2), Verse: ip(2)},
					End:   &Reference{Book: 2, Chapter: ip(1), Verse: ip(1)},
				}},
			},
			want: "Genesis 2:2,Exodus 1:1",
		},
		{
			name: "multiple ranges returned in canonical order",
			query: Query{
				Translation: "KJV",
				Ranges: []Range{
					{
						Start: Reference{Book: 43, Chapter: ip(3), Verse: ip(16)},
						End:   &Reference{Book: 43, Chapter: ip(3), Verse: ip(16)},
					},
					{
						Start: Reference{Book: 1, Chapter: ip(1), Verse: ip(1)},
						End:   &Reference{Book: 1, Chapter: ip(1), Verse: ip(1)},
					},
				},
			},
			want: "Genesis 1:1,John 3:16",
		},
		{
			name: "translation filter",
			query: Query{
				Translation: "ESV",
				Ranges:      []Range{{Start: Reference{Book: 1}, End: &Reference{Book: 66}}},
			},
			want: "Genesis 3:1,Acts 1:1",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := repo.GetScripture(tc.query)
			if err != nil {
				t.Fatalf("GetScripture: %v", err)
			}
			if s := verseLabels(got); s != tc.want {
				t.Errorf("got %q, want %q", s, tc.want)
			}
		})
	}
}
