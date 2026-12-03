package kado

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestSafetyIdentifier(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("KADO_SAFETY_IDENTIFIER", "")

	var calls sync.WaitGroup
	var ids [8]string
	for i := range ids {
		calls.Go(func() {
			id, err := safetyIdentifier()
			if err != nil {
				t.Errorf("generate safety identifier: %v", err)
			}
			ids[i] = id
		})
	}
	calls.Wait()

	saved, err := readID(filepath.Join(home, ".config", "tgpt", "kado-user-id"))
	if err != nil {
		t.Fatal(err)
	}
	if id := uuid.MustParse(saved); id.Version() != 4 {
		t.Fatalf("expected a random UUID, got %q", saved)
	}
	for _, id := range ids {
		if id != saved {
			t.Fatalf("got %q, expected the saved ID %q", id, saved)
		}
	}

	t.Setenv("KADO_SAFETY_IDENTIFIER", "custom-user")
	if id, err := safetyIdentifier(); err != nil || id != "custom-user" {
		t.Fatalf("got %q (%v), expected the configured override", id, err)
	}
}
