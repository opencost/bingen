package stringutil

import "testing"

func TestNoOpStringBank_AlwaysAllocates(t *testing.T) {
	sb := NewNoOpStringBank()

	calls := 0
	for i := 0; i < 3; i++ {
		got, cached := sb.LoadOrStoreFunc("key", func() string {
			calls++
			return "value"
		})
		if got != "value" {
			t.Fatalf("got %q, want %q", got, "value")
		}
		if cached {
			t.Fatal("no-op bank must never report a cache hit")
		}
	}
	if calls != 3 {
		t.Fatalf("allocator called %d times, want 3", calls)
	}

	sb.Clear() // must not panic
}
