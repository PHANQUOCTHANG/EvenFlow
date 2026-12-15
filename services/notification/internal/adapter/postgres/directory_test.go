package postgres

import (
	"context"
	"testing"

	"github.com/eventflow/eventflow/services/notification/internal/port"
)

func TestDirectory_InvalidIdentityUUIDSkipsDB(t *testing.T) {
	dir := NewDirectory(nil)

	for _, id := range []string{"", "not-a-uuid", "12345"} {
		rec, err := dir.Lookup(context.Background(), id, "also-not-uuid")
		if err != nil {
			t.Fatalf("unexpected error for %q: %v", id, err)
		}
		if rec != (port.Recipient{}) {
			t.Fatalf("expected zero recipient for %q, got %+v", id, rec)
		}
	}
}
