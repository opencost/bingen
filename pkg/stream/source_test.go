package stream

import (
	"errors"
	"iter"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
)

var errSource = errors.New("source failed")

func TestSliceSource_ForEach(t *testing.T) {
	values := slices.Values([]string{"a", "b", "c"})
	failed := func() error { return errSource }
	ok := func() error { return nil }

	tests := map[string]struct {
		source  SliceSource[string]
		want    []string // elements passed to the callback
		wantErr string   // substring of the returned error, "" for success
	}{
		"nil source":                 {},
		"empty source":               {source: SliceSource[string]{All: slices.Values([]string{})}},
		"exact length":               {source: SliceSource[string]{Len: 3, All: values}, want: []string{"a", "b", "c"}},
		"exact length without error": {source: SliceSource[string]{Len: 3, All: values, Err: ok}, want: []string{"a", "b", "c"}},
		"too few elements":           {source: SliceSource[string]{Len: 4, All: values}, want: []string{"a", "b", "c"}, wantErr: "got 3"},
		"too many elements":          {source: SliceSource[string]{Len: 2, All: values}, want: []string{"a", "b"}, wantErr: "more than"},
		"length without elements":    {source: SliceSource[string]{Len: 2}, wantErr: "got 0"},
		"elements without length":    {source: SliceSource[string]{All: values}, wantErr: "more than"},
		"negative length":            {source: SliceSource[string]{Len: -1, All: values}, wantErr: "invalid length"},
		"length exceeds wire format": {source: SliceSource[string]{Len: math.MaxInt32 + 1, All: values}, wantErr: "invalid length"},
		// the source's own error is the cause of a short iteration, so it is reported instead
		"source error with short iteration": {source: SliceSource[string]{Len: 4, All: values, Err: failed}, want: []string{"a", "b", "c"}, wantErr: errSource.Error()},
		"source error with exact length":    {source: SliceSource[string]{Len: 3, All: values, Err: failed}, want: []string{"a", "b", "c"}, wantErr: errSource.Error()},
		"source error with nil iterator":    {source: SliceSource[string]{Err: failed}, wantErr: errSource.Error()},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var got []string
			err := tt.source.ForEach(func(s string) error {
				got = append(got, s)
				return nil
			})

			if !slices.Equal(got, tt.want) {
				t.Errorf("elements = %q, want %q", got, tt.want)
			}
			if tt.wantErr == "" && err != nil {
				t.Errorf("ForEach() = %v, want nil", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("ForEach() = %v, want an error containing %q", err, tt.wantErr)
			}
		})
	}
}

// TestSource_ForEach_StopsOnError asserts that a callback error ends the
// iteration immediately and is returned as is.
func TestSource_ForEach_StopsOnError(t *testing.T) {
	errCallback := errors.New("callback failed")

	yielded := 0
	var all iter.Seq[int] = func(yield func(int) bool) {
		for yielded < 100 {
			yielded++
			if !yield(yielded) {
				return
			}
		}
	}

	source := SliceSource[int]{Len: 100, All: all, Err: func() error { return errSource }}
	err := source.ForEach(func(i int) error {
		if i == 3 {
			return errCallback
		}
		return nil
	})
	if err != errCallback {
		t.Errorf("ForEach() = %v, want %v", err, errCallback)
	}
	if yielded != 3 {
		t.Errorf("source yielded %d elements, want 3", yielded)
	}
}

func TestMapSource_ForEach(t *testing.T) {
	want := map[string]int{"a": 1, "b": 2}

	got := map[string]int{}
	source := MapSource[string, int]{Len: len(want), All: maps.All(want)}
	if err := source.ForEach(func(k string, v int) error {
		got[k] = v
		return nil
	}); err != nil {
		t.Fatalf("ForEach() = %v", err)
	}
	if !maps.Equal(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}

	source.Len++
	if err := source.ForEach(func(string, int) error { return nil }); err == nil {
		t.Error("ForEach() with a missing entry = nil, want an error")
	}
}
