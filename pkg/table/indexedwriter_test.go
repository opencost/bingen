package table

import (
	"reflect"
	"testing"

	"github.com/opencost/bingen/pkg/util"
)

func TestIndexedStringTableWriter_AddOrGet(t *testing.T) {
	w := NewIndexedStringTableWriter()

	if got := w.AddOrGet("a"); got != 0 {
		t.Fatalf("AddOrGet(a) = %d, want 0", got)
	}
	if got := w.AddOrGet("b"); got != 1 {
		t.Fatalf("AddOrGet(b) = %d, want 1", got)
	}
	if got := w.AddOrGet("a"); got != 0 {
		t.Fatalf("repeated AddOrGet(a) = %d, want 0", got)
	}
	if got := w.AddOrGet(""); got != 2 {
		t.Fatalf("AddOrGet(empty) = %d, want 2", got)
	}
}

func TestIndexedStringTableWriter_ToSlice(t *testing.T) {
	w := NewIndexedStringTableWriter()

	empty := w.ToSlice()
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty ToSlice = %#v, want non-nil empty slice", empty)
	}

	for _, s := range []string{"x", "y", "z", "x"} {
		w.AddOrGet(s)
	}
	if got, want := w.ToSlice(), []string{"x", "y", "z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ToSlice = %v, want %v", got, want)
	}
}

func TestIndexedStringTableWriter_WriteToRoundTrip(t *testing.T) {
	w := NewIndexedStringTableWriter()
	in := []string{"alpha", "", "gamma"}
	for _, s := range in {
		w.AddOrGet(s)
	}

	buff := util.NewBufferFromBytes(w.ToBytes())
	if tag := string(buff.ReadBytes(len(BinaryTagStringTable))); tag != BinaryTagStringTable {
		t.Fatalf("tag = %q, want %q", tag, BinaryTagStringTable)
	}

	r := NewSliceStringTableReaderFrom(buff)
	defer r.Close()

	if r.Len() != len(in) {
		t.Fatalf("Len = %d, want %d", r.Len(), len(in))
	}
	for i, want := range in {
		if got := r.At(i); got != want {
			t.Fatalf("At(%d) = %q, want %q", i, got, want)
		}
	}
}

func TestIndexedStringTableWriter_EmptyToBytes(t *testing.T) {
	buff := util.NewBufferFromBytes(NewIndexedStringTableWriter().ToBytes())
	if tag := string(buff.ReadBytes(len(BinaryTagStringTable))); tag != BinaryTagStringTable {
		t.Fatalf("tag = %q, want %q", tag, BinaryTagStringTable)
	}
	if n := buff.ReadInt(); n != 0 {
		t.Fatalf("table length = %d, want 0", n)
	}
}
