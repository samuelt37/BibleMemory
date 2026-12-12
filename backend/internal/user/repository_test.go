package user

import (
	"testing"

	"github.com/samuelt37/BibleMemory/internal/testutil"
)

func TestRepo_InitTable_Idempotent(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)

	if err := repo.InitTable(); err != nil {
		t.Fatalf("first InitTable: %v", err)
	}
	if err := repo.InitTable(); err != nil {
		t.Fatalf("second InitTable: %v", err)
	}
}

func TestRepo_CreateAndGetByClerkID(t *testing.T) {
	db := testutil.NewPG(t)
	repo := NewRepository(db)

	got, err := repo.GetByClerkID("missing_user")
	if err != nil || got != nil {
		t.Fatalf("missing user: got=%+v err=%v, want nil,nil", got, err)
	}

	created, err := repo.Create("clerk_123")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if created.ID == 0 || created.ClerkUserID != "clerk_123" {
		t.Fatalf("unexpected created user: %+v", created)
	}

	found, err := repo.GetByClerkID("clerk_123")
	if err != nil {
		t.Fatalf("GetByClerkID: %v", err)
	}
	if found == nil || found.ID != created.ID || found.ClerkUserID != "clerk_123" {
		t.Fatalf("found=%+v, want ID=%d ClerkUserID=clerk_123", found, created.ID)
	}

	if _, err := repo.Create("clerk_123"); err == nil {
		t.Fatal("expected error when creating duplicate clerk_user_id")
	}
}
