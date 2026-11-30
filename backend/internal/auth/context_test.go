package auth

import (
	"context"
	"testing"
)

func TestUserIDContext(t *testing.T) {
	ctx := context.Background()

	if id, ok := UserIDFromContext(ctx); ok || id != 0 {
		t.Fatalf("expected missing user ID, got (%d, %v)", id, ok)
	}

	ctxWithWrongType := context.WithValue(ctx, userIDKey, "42")
	if id, ok := UserIDFromContext(ctxWithWrongType); ok || id != 0 {
		t.Fatalf("expected wrong type to return (0, false), got (%d, %v)", id, ok)
	}

	ctxWithID := WithUserID(ctx, 42)
	id, ok := UserIDFromContext(ctxWithID)
	if !ok || id != 42 {
		t.Fatalf("got (%d, %v), want (42, true)", id, ok)
	}
}
