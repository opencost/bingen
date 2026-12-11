package table

import (
	"testing"

	"github.com/opencost/bingen/pkg/util"
)

func TestPrepassStringTableWriter_AddOrGet(t *testing.T) {
	w := NewPrepassStringTableWriter()

	if got := w.AddOrGet("a"); got != 0 {
		t.Fatalf("AddOrGet(a) = %d, want 0", got)
	}
	if got := w.AddOrGet("b"); got != 1 {
		t.Fatalf("AddOrGet(b) = %d, want 1", got)
	}
	if got := w.AddOrGet("a"); got != 0 {
		t.Fatalf("repeated AddOrGet(a) = %d, want 0", got)
	}
	if got := w.prepass["a"].count; got != 2 {
		t.Fatalf("count(a) = %d, want 2", got)
	}
}

func TestPrepassStringTableWriter_WriteSortedTo(t *testing.T) {
	w := NewPrepassStringTableWriter()
	// frequency: hot=3, warm=2, cold=1 (inserted coldest first)
	for _, s := range []string{"cold", "warm", "hot", "hot", "warm", "hot"} {
		w.AddOrGet(s)
	}

	buff := util.NewBuffer()
	sorted := w.WriteSortedTo(buff)

	// the returned writer must use the sorted order
	for i, s := range []string{"hot", "warm", "cold"} {
		if got := sorted.AddOrGet(s); got != i {
			t.Fatalf("sorted index of %q = %d, want %d", s, got, i)
		}
	}

	if tag := string(buff.ReadBytes(len(BinaryTagStringTable))); tag != BinaryTagStringTable {
		t.Fatalf("tag = %q, want %q", tag, BinaryTagStringTable)
	}
	r := NewSliceStringTableReaderFrom(buff)
	defer r.Close()

	for i, want := range []string{"hot", "warm", "cold"} {
		if got := r.At(i); got != want {
			t.Fatalf("At(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestPrepassStringTableWriter_WriteToPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected WriteTo to panic")
		}
	}()
	NewPrepassStringTableWriter().WriteTo(util.NewBuffer())
}
