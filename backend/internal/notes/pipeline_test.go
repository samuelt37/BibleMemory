package notes

import (
	"reflect"
	"testing"
)

func intPtr(v int) *int { return &v }

func TestChunkText(t *testing.T) {
	t.Run("groups paragraphs up to targetWords", func(t *testing.T) {
		text := "one two three\n\nfour five\n\nsix seven eight nine"
		chunks := chunkText(text, 5)
		want := []string{
			"one two three\n\nfour five",
			"six seven eight nine",
		}
		if !reflect.DeepEqual(chunks, want) {
			t.Fatalf("got %#v, want %#v", chunks, want)
		}
	})

	t.Run("splits oversized single paragraph", func(t *testing.T) {
		text := "a b c d e f g"
		chunks := chunkText(text, 3)
		want := []string{"a b c", "d e f", "g"}
		if !reflect.DeepEqual(chunks, want) {
			t.Fatalf("got %#v, want %#v", chunks, want)
		}
	})

	t.Run("handles empty and whitespace input", func(t *testing.T) {
		if chunks := chunkText("   \n\n  ", 10); len(chunks) != 0 {
			t.Fatalf("expected 0 chunks, got %#v", chunks)
		}
	})
}

func TestDedupeOverlapsAndRangesOverlap(t *testing.T) {
	refs := []verseRef{
		{BookID: intPtr(43), Chapter: intPtr(3), Quotes: []string{"chapter quote"}},
		{BookID: intPtr(43), Chapter: intPtr(3), VerseStart: intPtr(16), VerseEnd: intPtr(17), Quotes: []string{"verse quote"}},
		{BookID: intPtr(43), Chapter: intPtr(3), VerseStart: intPtr(17), VerseEnd: intPtr(18), Quotes: []string{"overlap quote"}},
		{BookID: intPtr(45), Chapter: intPtr(8), VerseStart: intPtr(1), VerseEnd: intPtr(1), Quotes: []string{"romans quote"}},
	}

	got := dedupeOverlaps(refs)
	if len(got) != 2 {
		t.Fatalf("expected 2 merged refs, got %d (%+v)", len(got), got)
	}
	if got[0].VerseStart == nil || *got[0].VerseStart != 16 {
		t.Fatalf("expected more specific verse ref to replace whole-chapter ref, got %+v", got[0])
	}
	if len(got[0].Quotes) != 3 {
		t.Fatalf("expected all 3 quotes preserved on merged ref, got %v", got[0].Quotes)
	}
	if *got[1].BookID != 45 {
		t.Fatalf("expected Romans ref preserved, got %+v", got[1])
	}

	if !rangesOverlap(
		verseRef{VerseStart: intPtr(5), VerseEnd: nil},
		verseRef{VerseStart: intPtr(5), VerseEnd: intPtr(7)},
	) {
		t.Fatal("expected single verse without VerseEnd to overlap matching start")
	}
	if rangesOverlap(
		verseRef{VerseStart: intPtr(1), VerseEnd: intPtr(3)},
		verseRef{VerseStart: intPtr(4), VerseEnd: intPtr(6)},
	) {
		t.Fatal("expected disjoint verse ranges not to overlap")
	}
}

func TestQuoteValidationAndNormalization(t *testing.T) {
	chunk := "Paul wrote in Romans 8:1, \u201cThere is therefore now no condemnation\u201d \u2014 a vital truth."

	quotes := validQuotes(chunk, []string{
		`  "There is   therefore now no condemnation" -- a vital truth. `,
		`“There is therefore now no condemnation” — a vital truth.`, // duplicate after normalization
		`not present in chunk`,
		`   `,
	})
	if len(quotes) != 1 {
		t.Fatalf("expected 1 valid deduplicated quote, got %#v", quotes)
	}
	if got := normalize("Hello\u2019s \u2013 World"); got != "hello's - world" {
		t.Fatalf("normalize got %q", got)
	}
}

func TestCleanJSONFenceAndBuildMatchBody(t *testing.T) {
	fenced := "\n  ```json\n{\"refs\": []}\n```\t\n"
	if got := cleanJSONFence(fenced); got != `{"refs": []}` {
		t.Fatalf("cleanJSONFence got %q", got)
	}

	plainFence := "```\n{\"refs\": []}\n```"
	if got := cleanJSONFence(plainFence); got != `{"refs": []}` {
		t.Fatalf("cleanJSONFence plain got %q", got)
	}

	bodyDefault := buildMatchBody("prompt", nil)
	cfg := bodyDefault["generationConfig"].(map[string]any)
	if _, ok := cfg["temperature"]; ok {
		t.Fatal("did not expect temperature when nil")
	}
	if cfg["responseMimeType"] != "application/json" {
		t.Fatalf("unexpected responseMimeType: %v", cfg["responseMimeType"])
	}

	temp := 0.7
	bodyRetry := buildMatchBody("prompt", &temp)
	cfgRetry := bodyRetry["generationConfig"].(map[string]any)
	if cfgRetry["temperature"] != 0.7 {
		t.Fatalf("expected temperature 0.7, got %v", cfgRetry["temperature"])
	}

	if got := cleanJSONFence(`{"a":1}`); got != `{"a":1}` {
		t.Fatalf("expected unfenced JSON unchanged, got %q", got)
	}
}
