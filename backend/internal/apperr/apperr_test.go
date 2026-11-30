package apperr

import (
	"errors"
	"fmt"
	"testing"
)

func TestSentinelErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"ErrNotFound", ErrNotFound, "not found"},
		{"ErrForbidden", ErrForbidden, "forbidden"},
		{"ErrExpired", ErrExpired, "expired"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.err.Error() != tc.want {
				t.Fatalf("got %q, want %q", tc.err.Error(), tc.want)
			}
			wrapped := fmt.Errorf("wrap: %w", tc.err)
			if !errors.Is(wrapped, tc.err) {
				t.Fatalf("expected wrapped error to match %v", tc.err)
			}
		})
	}

	if errors.Is(ErrNotFound, ErrForbidden) || errors.Is(ErrForbidden, ErrExpired) {
		t.Fatal("sentinel errors must be distinct")
	}
}
