package store

import (
	"context"
	"testing"
)

func TestSeenAndUpdate(t *testing.T) {
	t.Parallel()

	s, err := NewDedupeStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewDedupeStore() error = %v", err)
	}
	defer s.Close()

	ctx := context.Background()

	seen, err := s.SeenAndUpdate(ctx, "1:2", "sha1")
	if err != nil {
		t.Fatalf("SeenAndUpdate first error = %v", err)
	}
	if seen {
		t.Fatalf("first call should not be seen")
	}

	seen, err = s.SeenAndUpdate(ctx, "1:2", "sha1")
	if err != nil {
		t.Fatalf("SeenAndUpdate second error = %v", err)
	}
	if !seen {
		t.Fatalf("second call should be seen")
	}

	seen, err = s.SeenAndUpdate(ctx, "1:2", "sha2")
	if err != nil {
		t.Fatalf("SeenAndUpdate third error = %v", err)
	}
	if seen {
		t.Fatalf("new sha should not be seen")
	}
}
