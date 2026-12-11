package table

import (
	"testing"

	"github.com/opencost/bingen/pkg/util"
)

func sliceTableBuffer(strs ...string) *util.Buffer {
	buff := util.NewBuffer()
	buff.WriteInt(len(strs))
	for _, s := range strs {
		buff.WriteString(s)
	}
	return buff
}

func TestSliceStringTableReader_At(t *testing.T) {
	in := []string{"one", "", "three"}
	r := NewSliceStringTableReaderFrom(sliceTableBuffer(in...))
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

func TestSliceStringTableReader_AtOutOfBoundsPanics(t *testing.T) {
	r := NewSliceStringTableReaderFrom(sliceTableBuffer("only"))
	defer r.Close()

	for _, idx := range []int{-1, 1, 100} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("expected At(%d) to panic", idx)
				}
			}()
			r.At(idx)
		}()
	}
}

func TestSliceStringTableReader_Empty(t *testing.T) {
	r := NewSliceStringTableReaderFrom(sliceTableBuffer())
	defer r.Close()

	if r.Len() != 0 {
		t.Fatalf("Len = %d, want 0", r.Len())
	}
}

func TestSliceStringTableReader_NilLen(t *testing.T) {
	var r *SliceStringTableReader
	if r.Len() != 0 {
		t.Fatalf("nil Len = %d, want 0", r.Len())
	}
}

func TestSliceStringTableReader_Close(t *testing.T) {
	r := NewSliceStringTableReaderFrom(sliceTableBuffer("a", "b"))
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if r.Len() != 0 {
		t.Fatalf("Len after Close = %d, want 0", r.Len())
	}
}
