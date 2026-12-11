package stringutil

import "testing"

func TestStringBank_LoadOrStoreFuncAndClear(t *testing.T) {
	sb := NewStringBank()

	calls := 0
	alloc := func() string {
		calls++
		return "value"
	}

	if got, cached := sb.LoadOrStoreFunc("value", alloc); got != "value" || cached {
		t.Fatalf("first load = (%q, %v), want (value, false)", got, cached)
	}
	if got, cached := sb.LoadOrStoreFunc("value", alloc); got != "value" || !cached {
		t.Fatalf("second load = (%q, %v), want (value, true)", got, cached)
	}
	if calls != 1 {
		t.Fatalf("allocator called %d times, want 1", calls)
	}

	sb.Clear()
	if _, cached := sb.LoadOrStoreFunc("value", alloc); cached {
		t.Fatal("expected a miss after Clear")
	}
	if calls != 2 {
		t.Fatalf("allocator called %d times after Clear, want 2", calls)
	}
}
