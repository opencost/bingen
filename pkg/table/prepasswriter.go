package table

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/opencost/bingen/pkg/util"
)

// entry struct used for sorting the table
type entry struct {
	s     string
	index int
}

// PrepassStringTableWriter maps strings to specific indices for encoding, sorted by the total
// number of times they're accessed.
//
// It is used in two phases: a pre-pass collects every string that will be encoded, then
// WriteSortedTo writes the table. From then on, the table only looks up the strings it wrote. It
// cannot collect more strings or be written again, because the new indices would not match the
// table that was already written.
type PrepassStringTableWriter struct {
	indices map[string]int
	counts  []int
	written bool
}

// NewPrepassStringTableWriter creates a new PrepassStringTableWriter instance.
func NewPrepassStringTableWriter() *PrepassStringTableWriter {
	return &PrepassStringTableWriter{
		indices: make(map[string]int),
	}
}

// AddOrGet retrieves a string entry's index if it exists. Otherwise, it adds the entry and returns the new index.
// Once the table has been written, it panics if the entry does not exist.
func (st *PrepassStringTableWriter) AddOrGet(s string) int {
	if ind, ok := st.indices[s]; ok {
		if !st.written {
			st.counts[ind]++
		}
		return ind
	}

	if st.written {
		panic(fmt.Errorf("string %q was not collected before the string table was written", s))
	}

	current := len(st.counts)
	st.indices[s] = current
	st.counts = append(st.counts, 1)
	return current
}

// WriteSortedTo sorts the string table by the number of accesses (descending), then by the order in
// which strings were first added, and writes the table in that order. The table is re-indexed in
// place to match, and returned for use in looking up the sorted indices. It panics if the table has
// already been written.
func (st *PrepassStringTableWriter) WriteSortedTo(buff *util.Buffer) StringTableWriter {
	if st.written {
		panic(errors.New("string table has already been written"))
	}
	st.written = true

	// start in collection order
	entries := make([]entry, len(st.indices))
	for s, ind := range st.indices {
		entries[ind] = entry{
			s:     s,
			index: ind,
		}
	}

	// sort by occurrences first, then by insertion index
	slices.SortFunc(entries, func(a, b entry) int {
		return cmp.Or(
			cmp.Compare(st.counts[b.index], st.counts[a.index]),
			cmp.Compare(a.index, b.index),
		)
	})
	st.counts = nil

	// bingen string table header
	buff.WriteBytes([]byte(BinaryTagStringTable))
	buff.WriteInt(len(entries)) // table length
	for i, e := range entries {
		buff.WriteString(e.s)
		st.indices[e.s] = i
	}

	return st
}

// WriteTo will write the StringTable data (with the header) to the provided
// Buffer starting a the current write position
func (st *PrepassStringTableWriter) WriteTo(buff *util.Buffer) {
	panic("Prepass StringTableWriter cannot write directly")
}
