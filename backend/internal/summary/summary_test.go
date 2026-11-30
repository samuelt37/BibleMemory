package summary

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/samuelt37/BibleMemory/internal/scripture"
)

func TestConcatVerses(t *testing.T) {
	if got := concatVerses(nil); got != "" {
		t.Fatalf("got %q, want empty", got)
	}

	got := concatVerses([]scripture.VerseInfo{
		{Text: "In the beginning"},
		{Text: "God created the heaven and the earth."},
	})
	want := "In the beginning God created the heaven and the earth."
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestMatchQuote(t *testing.T) {
	feedback := "Your summary captured faith, hope, and love well."

	cases := []struct {
		name  string
		quote string
		want  string
	}{
		{"empty", "   ", ""},
		{"exact match", "  faith, hope, and love  ", "faith, hope, and love"},
		{"trailing punctuation stripped", "faith, hope, and love well!", "faith, hope, and love well"},
		{"not found", "patience and kindness", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := matchQuote(feedback, tc.quote); got != tc.want {
				t.Fatalf("matchQuote(%q) = %q, want %q", tc.quote, got, tc.want)
			}
		})
	}
}

func TestBuildGradingPrompt(t *testing.T) {
	prompt := buildGradingPrompt(
		[]string{"Jesus loves the world.", "Love is patient."},
		[]string{"For God so loved the world...", "Charity suffereth long..."},
		[]string{"[Note 1: John 3]\nFocus on agape.", ""},
	)

	checks := []string{
		"Respond ONLY with a JSON array of exactly 2 elements",
		"--- Item 1 ---",
		"Passage: For God so loved the world...",
		"Saved notes for this book:\n[Note 1: John 3]\nFocus on agape.",
		"User's summary: Jesus loves the world.",
		"--- Item 2 ---",
		"User's summary: Love is patient.",
	}
	for _, want := range checks {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
	if strings.Contains(prompt, "User's summary: Love is patient.\nSaved notes") {
		t.Error("item 2 should not contain notes section")
	}
}

func TestCheckSummaryValidationAndEmpty(t *testing.T) {
	svc := NewService(nil, nil)

	_, err := svc.CheckSummary(context.Background(), Request{
		Scripture: scripture.Query{
			Translation: "KJV",
			Ranges:      []scripture.Range{{Start: scripture.Reference{Book: 1}}},
		},
		Answers: []string{},
	}, 0)
	if err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("expected count mismatch error, got %v", err)
	}

	res, err := svc.CheckSummary(context.Background(), Request{
		Scripture: scripture.Query{Translation: "KJV", Ranges: []scripture.Range{}},
		Answers:   []string{},
	}, 0)
	if err != nil || len(res) != 0 {
		t.Fatalf("expected empty results for empty ranges, got (%v, %v)", res, err)
	}
}

func TestSummaryHandler(t *testing.T) {
	h := NewHandler(NewService(nil, nil))

	t.Run("invalid JSON returns 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/check", strings.NewReader("{bad"))
		rec := httptest.NewRecorder()
		h.CheckSummary(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("mismatched answers and ranges returns 400", func(t *testing.T) {
		body := `{"scripture":{"translation":"KJV","ranges":[{"start":{"book":1}}]},"answers":["a","b"]}`
		req := httptest.NewRequest(http.MethodPost, "/check", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.CheckSummary(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("empty ranges returns 200 []", func(t *testing.T) {
		body := `{"scripture":{"translation":"KJV","ranges":[]},"answers":[]}`
		req := httptest.NewRequest(http.MethodPost, "/check", strings.NewReader(body))
		rec := httptest.NewRecorder()
		h.CheckSummary(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var out []Result
		if err := json.NewDecoder(rec.Body).Decode(&out); err != nil || len(out) != 0 {
			t.Fatalf("unexpected response: %+v, err=%v", out, err)
		}
	})
}
