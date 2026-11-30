package notes

import (
	"reflect"
	"strings"
	"testing"
)

func TestTimestampParsingAndFormatting(t *testing.T) {
	if got := formatTS(0); got != "[00:00]" {
		t.Fatalf("formatTS(0) = %q, want [00:00]", got)
	}
	if got := formatTS(65); got != "[01:05]" {
		t.Fatalf("formatTS(65) = %q, want [01:05]", got)
	}
	if got := formatTS(3661); got != "[1:01:01]" {
		t.Fatalf("formatTS(3661) = %q, want [1:01:01]", got)
	}

	input := "[0:05] Hello world [1:02:03] next"
	if got := offsetTimestamps(input, 0); got != input {
		t.Fatalf("offsetTimestamps with 0 changed text: %q", got)
	}
	got := offsetTimestamps(input, 600)
	if !strings.Contains(got, "[10:05]") || !strings.Contains(got, "[1:12:03]") {
		t.Fatalf("unexpected offsetTimestamps result: %q", got)
	}
}

func TestParseTimestamped(t *testing.T) {
	raw := `
	[00:00] Welcome everyone.
	Today we read Genesis 1.

	[01:15] [Slide: Genesis 1:1]
	[01:20] In the beginning God created the heavens.
	`

	clean, segs := parseTimestamped(raw)
	if strings.Contains(clean, "[00:00]") || strings.Contains(clean, "[01:15]") {
		t.Fatalf("clean text should strip timestamps, got %q", clean)
	}
	if !strings.Contains(clean, "[Slide: Genesis 1:1]\nIn the beginning") {
		t.Fatalf("expected slide marker on its own line, got %q", clean)
	}
	if len(segs) != 3 {
		t.Fatalf("expected 3 segments, got %d (%+v)", len(segs), segs)
	}
	if segs[0].Seconds != 0 || segs[1].Seconds != 75 || segs[2].Seconds != 80 {
		t.Fatalf("unexpected segment seconds: %+v", segs)
	}
	for _, s := range segs {
		if s.Offset < 0 || s.Offset > len(clean) {
			t.Fatalf("segment offset out of bounds: %+v (len=%d)", s, len(clean))
		}
	}
}

func TestSecondsAtAndFindFrom(t *testing.T) {
	if got := secondsAt(nil, 10); got != nil {
		t.Fatalf("expected nil for empty segments, got %d", *got)
	}

	segs := []Segment{
		{Offset: 10, Seconds: 30},
		{Offset: 50, Seconds: 90},
		{Offset: 120, Seconds: 180},
	}

	cases := []struct {
		offset int
		want   int
	}{
		{0, 30},   // before first falls back to first
		{10, 30},  // exact match
		{49, 30},  // just before second
		{50, 90},  // exact match second
		{119, 90}, // between second and third
		{200, 180},
	}
	for _, tc := range cases {
		got := secondsAt(segs, tc.offset)
		if got == nil || *got != tc.want {
			t.Errorf("secondsAt(%d) = %v, want %d", tc.offset, got, tc.want)
		}
	}

	raw := "First paragraph about grace. Second paragraph about faith and hope in Christ Jesus our Lord."
	if idx := findFrom(raw, 0, "  Second paragraph"); idx != strings.Index(raw, "Second paragraph") {
		t.Fatalf("findFrom got %d, want %d", idx, strings.Index(raw, "Second paragraph"))
	}
	if idx := findFrom(raw, 0, "   "); idx != -1 {
		t.Fatalf("expected -1 for empty probe, got %d", idx)
	}
	if idx := findFrom(raw, len(raw)+1, "First"); idx != -1 {
		t.Fatalf("expected -1 when from > len(raw), got %d", idx)
	}
	longContent := "Second paragraph about faith and hope in Christ Jesus our Lord." + strings.Repeat(" extra", 20)
	if idx := findFrom(raw, 0, longContent); idx < 0 {
		t.Fatal("expected findFrom to match first 60 bytes of long content")
	}

	// Verify tsSeconds directly
	if got := tsSeconds([]string{"", "1", "02", "03"}); got != 3723 {
		t.Fatalf("tsSeconds = %d, want 3723", got)
	}
	if !reflect.DeepEqual(segs[0], Segment{Offset: 10, Seconds: 30}) {
		t.Fatal("sanity check failed")
	}
}
