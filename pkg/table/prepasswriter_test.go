package table

import (
	"bytes"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/opencost/bingen/pkg/util"
)

// collect adds each string to a new prepass table, in order.
func collect(strs ...string) *PrepassStringTableWriter {
	st := NewPrepassStringTableWriter()
	for _, s := range strs {
		st.AddOrGet(s)
	}
	return st
}

// decodeTable reads back an encoded string table.
func decodeTable(t *testing.T, data []byte) []string {
	t.Helper()

	body, ok := bytes.CutPrefix(data, []byte(BinaryTagStringTable))
	if !ok {
		t.Fatalf("encoded table does not start with %q", BinaryTagStringTable)
	}

	reader := NewSliceStringTableReaderFrom(util.NewBufferFromBytes(body))
	strs := make([]string, reader.Len())
	for i := range strs {
		strs[i] = reader.At(i)
	}
	return strs
}

// panicMessage runs f and returns the message it panics with, or "".
func panicMessage(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

func TestPrepassStringTableWriter_WriteSortedTo(t *testing.T) {
	tests := map[string]struct {
		collected []string
		want      []string
	}{
		"empty table":                       {want: []string{}},
		"single string":                     {collected: []string{"a"}, want: []string{"a"}},
		"most used first":                   {collected: []string{"a", "b", "b", "c", "c", "c"}, want: []string{"c", "b", "a"}},
		"already sorted":                    {collected: []string{"a", "a", "b"}, want: []string{"a", "b"}},
		"ties keep first-seen order":        {collected: []string{"d", "b", "c", "a"}, want: []string{"d", "b", "c", "a"}},
		"ties below a more used string":     {collected: []string{"z", "y", "x", "x"}, want: []string{"x", "z", "y"}},
		"empty string is an ordinary entry": {collected: []string{"a", "", ""}, want: []string{"", "a"}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			buff := util.NewBuffer()
			lookup := collect(tt.collected...).WriteSortedTo(buff)

			got := decodeTable(t, buff.Bytes())
			if !slices.Equal(got, tt.want) {
				t.Fatalf("encoded table = %q, want %q", got, tt.want)
			}

			// every lookup must return the position the string was written at,
			// however many times it is repeated
			for range 2 {
				for i, s := range got {
					if idx := lookup.AddOrGet(s); idx != i {
						t.Errorf("AddOrGet(%q) = %d, want %d", s, idx, i)
					}
				}
			}
		})
	}
}

// TestPrepassStringTableWriter_ManyStrings uses enough strings, with many tied
// counts, that an incorrect reindex or an unstable sort cannot pass by chance.
func TestPrepassStringTableWriter_ManyStrings(t *testing.T) {
	const total = 5000

	st := NewPrepassStringTableWriter()
	want := make([][]string, 8) // strings by number of uses, in first-seen order
	for i := range total {
		s, uses := fmt.Sprintf("string-%d", i), i%7+1
		for range uses {
			if idx := st.AddOrGet(s); idx != i {
				t.Fatalf("AddOrGet(%q) while collecting = %d, want %d", s, idx, i)
			}
		}
		want[uses] = append(want[uses], s)
	}
	slices.Reverse(want)

	buff := util.NewBuffer()
	lookup := st.WriteSortedTo(buff)

	got := decodeTable(t, buff.Bytes())
	if !slices.Equal(got, slices.Concat(want...)) {
		t.Fatal("encoded table is not sorted by uses, then first-seen order")
	}
	for i, s := range got {
		if idx := lookup.AddOrGet(s); idx != i {
			t.Fatalf("AddOrGet(%q) = %d, want %d", s, idx, i)
		}
	}
}

// TestPrepassStringTableWriter_AfterWrite asserts that a written table cannot
// grow or be written again: either would produce indices that do not match the
// encoded table.
func TestPrepassStringTableWriter_AfterWrite(t *testing.T) {
	for name, st := range map[string]*PrepassStringTableWriter{
		"populated table": collect("a", "b", "b"),
		"empty table":     collect(),
	} {
		t.Run(name, func(t *testing.T) {
			lookup := st.WriteSortedTo(util.NewBuffer())

			if msg := panicMessage(func() { lookup.AddOrGet("missing") }); !strings.Contains(msg, `"missing"`) {
				t.Errorf("AddOrGet of an uncollected string: panic = %q, want it to name the string", msg)
			}

			// the original table is the same table, not an independent copy
			if msg := panicMessage(func() { st.AddOrGet("late") }); !strings.Contains(msg, `"late"`) {
				t.Errorf("AddOrGet on the original table: panic = %q, want it to name the string", msg)
			}

			again := util.NewBuffer()
			if msg := panicMessage(func() { st.WriteSortedTo(again) }); msg == "" {
				t.Error("second WriteSortedTo did not panic")
			}
			if n := len(again.Bytes()); n != 0 {
				t.Errorf("second WriteSortedTo wrote %d bytes", n)
			}
		})
	}
}

func BenchmarkPrepassStringTableWriter(b *testing.B) {
	strs := make([]string, 100_000)
	for i := range strs {
		strs[i] = fmt.Sprintf("string-%d", i)
	}

	b.ReportAllocs()
	for b.Loop() {
		st := collect(strs...)
		st.WriteSortedTo(util.NewBufferFromWriter(io.Discard))
	}
}
