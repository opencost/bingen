package test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	bstream "github.com/opencost/bingen/pkg/stream"
	stringtable "github.com/opencost/bingen/pkg/table"
	"github.com/opencost/bingen/pkg/util"
	"github.com/opencost/bingen/tests/aliasdefault"
	"github.com/opencost/bingen/tests/aliases"
	"github.com/opencost/bingen/tests/aliasnil"
	"github.com/opencost/bingen/tests/aliasstruct"
	"github.com/opencost/bingen/tests/containerv2"
	"github.com/opencost/bingen/tests/nested"
	"github.com/opencost/bingen/tests/opencost"
	"github.com/opencost/bingen/tests/shared"
	"github.com/opencost/bingen/tests/streamfeed"
)

func sliceSource[S ~[]T, T any](s S) bstream.SliceSource[T] {
	if s == nil {
		return bstream.SliceSource[T]{}
	}

	return bstream.SliceSource[T]{
		Len: len(s),
		All: slices.Values(s),
	}
}

func mapSource[M ~map[K]V, K comparable, V any](m M) bstream.MapSource[K, V] {
	if m == nil {
		return bstream.MapSource[K, V]{}
	}

	return bstream.MapSource[K, V]{
		Len: len(m),
		All: maps.All(m),
	}
}

func feedSource(f *streamfeed.Feed) *streamfeed.FeedSource {
	return &streamfeed.FeedSource{
		// deliberately not in declaration order
		Meta:  mapSource(f.Meta),
		Count: f.Count,
		Tags:  sliceSource(f.Tags),
		Name:  f.Name,
	}
}

func ptr[T any](v T) *T { return &v }

var (
	testStart = time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	testEnd   = testStart.Add(24 * time.Hour)
)

func newAllocation(i int) *opencost.Allocation {
	return &opencost.Allocation{
		Name: fmt.Sprintf("alloc-%d", i),
		Properties: &opencost.AllocationProperties{
			Cluster:   "cluster-one",
			Namespace: fmt.Sprintf("namespace-%d", i%3),
			Labels:    opencost.AllocationLabels{"team": "a"},
		},
		Window:  opencost.NewWindow(&testStart, &testEnd),
		Start:   testStart,
		End:     testEnd,
		CPUCost: float64(i),
	}
}

// collectAllocations runs the pre-pass a caller would: it encodes each item to
// nowhere, so that the table collects exactly the strings the encoding uses.
func collectAllocations(t *testing.T, count int, extra ...string) *stringtable.PrepassStringTableWriter {
	t.Helper()

	table := stringtable.NewPrepassStringTableWriter()
	ctx := opencost.NewEncodingContextFromWriter(io.Discard, table)
	for i := range count {
		alloc := newAllocation(i)
		table.AddOrGet(alloc.Name)
		if err := alloc.MarshalBinaryWithContext(ctx); err != nil {
			t.Fatalf("collecting strings: %v", err)
		}
	}
	for _, s := range extra {
		table.AddOrGet(s)
	}
	return table
}

func allocations(count int) bstream.MapSource[string, *opencost.Allocation] {
	return bstream.MapSource[string, *opencost.Allocation]{
		Len: count,
		All: func(yield func(string, *opencost.Allocation) bool) {
			for i := range count {
				alloc := newAllocation(i)
				if !yield(alloc.Name, alloc) {
					return
				}
			}
		},
	}
}

// TestWriteStream_BytesMatchMarshal asserts that a write stream produces the
// same bytes as MarshalBinaryTo. Maps hold at most one entry, as the order of
// their entries is otherwise random.
func TestWriteStream_BytesMatchMarshal(t *testing.T) {
	window := opencost.NewWindow(&testStart, &testEnd)

	feed := func(f *streamfeed.Feed) (marshal, stream func(io.Writer) error) {
		return f.MarshalBinaryTo, func(w io.Writer) error {
			return streamfeed.NewFeedWriteStream(w).Stream(feedSource(f))
		}
	}

	holder := &aliasstruct.Holder{
		In:    aliasstruct.InnerAlias{Name: "in", Count: 1},
		Ptr:   &aliasstruct.InnerAlias{Name: "ptr", Count: 2},
		List:  []aliasstruct.InnerAlias{{Name: "a"}, {Name: "b"}},
		ByKey: map[string]aliasstruct.InnerAlias{"k": {Name: "v"}},
		Outer: aliasstruct.OuterAlias{Name: "outer"},
	}

	defaults := &aliasdefault.Holder{
		Name:  "n",
		Age:   1,
		Label: "label",
		On:    true,
		Tags:  aliasdefault.Tags{"a", "b"},
		Attrs: aliasdefault.Attrs{"k": "v"},
		Ptr:   aliasdefault.IntPtr(ptr(3)),
	}

	parent := aliases.NewGeneratedParent()
	parent.NameMap = shared.StrMap{"Bob": 1}
	parent.U32s = shared.UIntPtrList{ptr(uint32(1)), nil}
	parent.Slices = shared.DoubleSlice{{{"k": ptr(1)}, nil}, nil}

	// encoding runs the preprocess hook, which is what fills in the assets that
	// a streaming caller provides directly
	assetSet := opencost.NewAssetSet(testStart, testEnd, opencost.NewNode("node-1", "cluster-a", "provider-1", testStart, testEnd, window))

	tests := map[string]func() (marshal, stream func(io.Writer) error){
		"all field kinds": func() (_, _ func(io.Writer) error) {
			return feed(&streamfeed.Feed{Name: "n", Tags: []string{"a", "b"}, Count: 7, Meta: map[string]string{"k": "v"}})
		},
		"nil collections": func() (_, _ func(io.Writer) error) {
			return feed(&streamfeed.Feed{Name: "n"})
		},
		"empty collections": func() (_, _ func(io.Writer) error) {
			return feed(&streamfeed.Feed{Tags: []string{}, Meta: map[string]string{}})
		},
		"alias of a slice": func() (_, _ func(io.Writer) error) {
			h := &aliasnil.Holder{Name: "n", Tags: aliasnil.Tags{"a", "b"}, Count: 2}
			return h.MarshalBinaryTo, func(w io.Writer) error {
				return aliasnil.NewHolderWriteStream(w).Stream(&aliasnil.HolderSource{Name: h.Name, Tags: sliceSource(h.Tags), Count: h.Count})
			}
		},
		"aliases of structs": func() (_, _ func(io.Writer) error) {
			return holder.MarshalBinaryTo, func(w io.Writer) error {
				return aliasstruct.NewHolderWriteStream(w).Stream(&aliasstruct.HolderSource{
					In: holder.In, Ptr: holder.Ptr, List: sliceSource(holder.List), ByKey: mapSource(holder.ByKey), Outer: holder.Outer,
				})
			}
		},
		"versioned fields": func() (_, _ func(io.Writer) error) {
			return defaults.MarshalBinaryTo, func(w io.Writer) error {
				return aliasdefault.NewHolderWriteStream(w).Stream(&aliasdefault.HolderSource{
					Name: defaults.Name, Age: defaults.Age, Label: defaults.Label, On: defaults.On,
					Tags: sliceSource(defaults.Tags), Attrs: mapSource(defaults.Attrs), Ptr: defaults.Ptr,
				})
			}
		},
		"unexported field": func() (_, _ func(io.Writer) error) {
			c := &containerv2.Container{Name: "box", Children: []string{"a"}, Value: ptr(2.5)}
			return c.MarshalBinaryTo, func(w io.Writer) error {
				return containerv2.NewContainerWriteStream(w).Stream(&containerv2.ContainerSource{
					Name: c.Name, Children: sliceSource(c.Children), OldValue: 0, Value: c.Value,
				})
			}
		},
		"aliases of aliases": func() (_, _ func(io.Writer) error) {
			c := &nested.Chained{Tags: nested.MoreTags{"a", "b"}, Attrs: nested.MoreAttrs{"k": 1}}
			return c.MarshalBinaryTo, func(w io.Writer) error {
				return nested.NewChainedWriteStream(w).Stream(&nested.ChainedSource{Tags: sliceSource(c.Tags), Attrs: mapSource(c.Attrs)})
			}
		},
		"string table with external aliases": func() (_, _ func(io.Writer) error) {
			return parent.MarshalBinaryTo, func(w io.Writer) error {
				table := stringtable.NewPrepassStringTableWriter()
				if err := parent.MarshalBinaryWithContext(aliases.NewEncodingContextFromWriter(io.Discard, table)); err != nil {
					return err
				}
				return aliases.NewParentWriteStream(table, w).Stream(&aliases.ParentSource{
					Name: parent.Name, Age: parent.Age, FirstChild: parent.FirstChild, FirstChildInfo: parent.FirstChildInfo,
					Children: sliceSource(parent.Children), ChildrenInfo: sliceSource(parent.ChildrenInfo),
					FavoriteNumbers: sliceSource(parent.FavoriteNumbers), NameMap: mapSource(parent.NameMap),
					U32s: sliceSource(parent.U32s), Slices: sliceSource(parent.Slices),
				})
			}
		},
		"string table with interfaces": func() (_, _ func(io.Writer) error) {
			return assetSet.MarshalBinaryTo, func(w io.Writer) error {
				table := stringtable.NewPrepassStringTableWriter()
				if err := assetSet.MarshalBinaryWithContext(opencost.NewEncodingContextFromWriter(io.Discard, table)); err != nil {
					return err
				}
				return opencost.NewAssetSetWriteStream(table, w).Stream(&opencost.AssetSetSource{
					Assets: mapSource(assetSet.Map()), FromSource: assetSet.FromSource, Window: assetSet.Window,
				})
			}
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			marshal, stream := tt()

			var want, got bytes.Buffer
			if err := marshal(&want); err != nil {
				t.Fatalf("MarshalBinaryTo: %v", err)
			}
			if err := stream(&got); err != nil {
				t.Fatalf("Stream: %v", err)
			}
			if !bytes.Equal(got.Bytes(), want.Bytes()) {
				t.Fatalf("encodings differ:\n stream:  %x\n marshal: %x", got.Bytes(), want.Bytes())
			}
		})
	}
}

// TestWriteStream_AllocationSet writes items that are never held together, and
// reads them back with each of the existing decoders.
func TestWriteStream_AllocationSet(t *testing.T) {
	const count = 500

	var out bytes.Buffer
	table := collectAllocations(t, count, "test", "careful")
	err := opencost.NewAllocationSetWriteStream(table, &out).Stream(&opencost.AllocationSetSource{
		Allocations: allocations(count),
		FromSource:  "test",
		Window:      opencost.NewWindow(&testStart, &testEnd),
		Warnings:    sliceSource([]string{"careful"}),
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	want := map[string]*opencost.Allocation{}
	for i := range count {
		want[newAllocation(i).Name] = newAllocation(i)
	}

	check := func(t *testing.T, got *opencost.AllocationSet) {
		t.Helper()
		// Map() returns clones, which replace nil collections with empty ones
		if got.Length() != len(want) {
			t.Errorf("decoded %d allocations, want %d", got.Length(), len(want))
		}
		for name, alloc := range want {
			if !reflect.DeepEqual(got.Get(name), alloc) {
				t.Fatalf("decoded allocation %q differs from the one written", name)
			}
		}
		if got.FromSource != "test" || !slices.Equal(got.Warnings, []string{"careful"}) || got.Errors != nil {
			t.Errorf("decoded fields = %q, %q, %q", got.FromSource, got.Warnings, got.Errors)
		}
	}

	t.Run("UnmarshalBinary", func(t *testing.T) {
		got := new(opencost.AllocationSet)
		if err := got.UnmarshalBinary(slices.Clone(out.Bytes())); err != nil {
			t.Fatal(err)
		}
		check(t, got)
	})

	t.Run("file backed string table", func(t *testing.T) {
		config := opencost.DefaultBingenConfiguration()
		config.FileBackedStringTableEnabled = true
		config.FileBackedStringTableDir = t.TempDir()
		opencost.ConfigureBingen(config)
		defer opencost.ConfigureBingen(nil)

		got := new(opencost.AllocationSet)
		if err := got.UnmarshalBinaryFromReader(bytes.NewReader(out.Bytes())); err != nil {
			t.Fatal(err)
		}
		check(t, got)
	})

	t.Run("read stream", func(t *testing.T) {
		stream := opencost.NewAllocationSetStream(bytes.NewReader(out.Bytes()))
		defer stream.Close()

		got := map[string]*opencost.Allocation{}
		for fi, v := range stream.Stream() {
			if fi.Name == "allocations" {
				got[v.Index.(string)] = v.Value.(*opencost.Allocation)
			}
		}
		if err := stream.Error(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Error("streamed allocations differ from those written")
		}
	})
}

// TestWriteStream_BatchedMatchesMarshal is an end to end test of the use a write stream is made
// for: rows are read from a store a page at a time, twice, as a parquet reader reads row groups.
// The first pass collects the strings for the table, and the second streams the rows. The result
// must be the bytes MarshalBinaryTo writes for an AllocationSet holding all of the rows at once.
func TestWriteStream_BatchedMatchesMarshal(t *testing.T) {
	const (
		count    = 10_000
		pageSize = 256 // does not divide count, so the last page is partial
	)

	reference := opencost.NewAllocationSet(testStart, testEnd)
	for i := range count {
		if err := reference.Set(newAllocation(i)); err != nil {
			t.Fatal(err)
		}
	}
	reference.FromSource = "test"
	reference.Warnings = []string{"careful"}

	var want bytes.Buffer
	if err := reference.MarshalBinaryTo(&want); err != nil {
		t.Fatalf("MarshalBinaryTo: %v", err)
	}

	// MarshalBinaryTo writes the entries of a map in a random order, so the store holds its rows
	// in the order the reference wrote them
	order := wireOrder(t, want.Bytes())

	pages := func(yield func([]*opencost.Allocation) bool) {
		page := make([]*opencost.Allocation, 0, pageSize)
		for start := 0; start < len(order); start += pageSize {
			page = page[:0]
			for _, i := range order[start:min(start+pageSize, len(order))] {
				page = append(page, newAllocation(i))
			}
			if !yield(page) {
				return
			}
		}
	}

	// The table sorts strings by count, and strings with the same count by when they were first
	// added. MarshalBinaryTo collects the strings in one random map order, and writes them in
	// another, so that order cannot be reproduced. Adding the reference's strings first, in the
	// order it wrote them, adds one to every count, which keeps the reference's order.
	table := stringtable.NewPrepassStringTableWriter()
	for _, s := range tableStrings(t, want.Bytes()) {
		table.AddOrGet(s)
	}

	// first pass: collect the strings that the stream will encode
	table.AddOrGet(reference.FromSource)
	for _, s := range reference.Warnings {
		table.AddOrGet(s)
	}
	ctx := opencost.NewEncodingContextFromWriter(io.Discard, table)
	for page := range pages {
		for _, alloc := range page {
			table.AddOrGet(alloc.Name)
			if err := alloc.MarshalBinaryWithContext(ctx); err != nil {
				t.Fatalf("collecting strings: %v", err)
			}
		}
	}

	// second pass: stream the rows
	var got bytes.Buffer
	err := opencost.NewAllocationSetWriteStream(table, &got).Stream(&opencost.AllocationSetSource{
		Allocations: bstream.MapSource[string, *opencost.Allocation]{
			Len: len(order),
			All: func(yield func(string, *opencost.Allocation) bool) {
				for page := range pages {
					for _, alloc := range page {
						if !yield(alloc.Name, alloc) {
							return
						}
					}
				}
			},
		},
		ExternalKeys: mapSource(map[string]bool{}),
		IdleKeys:     mapSource(map[string]bool{}),
		FromSource:   reference.FromSource,
		Window:       opencost.NewWindow(&testStart, &testEnd),
		Warnings:     sliceSource(reference.Warnings),
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	if !bytes.Equal(got.Bytes(), want.Bytes()) {
		at := 0
		for at < min(got.Len(), want.Len()) && got.Bytes()[at] == want.Bytes()[at] {
			at++
		}
		t.Fatalf("stream wrote %d bytes and MarshalBinaryTo wrote %d, which first differ at offset %d", got.Len(), want.Len(), at)
	}
}

// wireOrder returns the index of each allocation in an encoded AllocationSet, in the order they
// were encoded.
func wireOrder(t *testing.T, data []byte) []int {
	t.Helper()

	stream := opencost.NewAllocationSetStream(bytes.NewReader(data))
	defer stream.Close()

	var order []int
	for fi, v := range stream.Stream() {
		if fi.Name != "allocations" {
			continue
		}
		var i int
		if _, err := fmt.Sscanf(v.Index.(string), "alloc-%d", &i); err != nil {
			t.Fatalf("allocation name %q: %v", v.Index, err)
		}
		order = append(order, i)
	}
	if err := stream.Error(); err != nil {
		t.Fatal(err)
	}
	return order
}

// tableStrings returns the strings of the string table that an encoding starts with, in order.
func tableStrings(t *testing.T, data []byte) []string {
	t.Helper()

	buff := util.NewBufferFromBytes(data)
	if tag := string(buff.ReadBytes(len(stringtable.BinaryTagStringTable))); tag != stringtable.BinaryTagStringTable {
		t.Fatalf("encoding starts with %q, not a string table", tag)
	}

	strs := make([]string, buff.ReadInt())
	for i := range strs {
		strs[i] = buff.ReadString()
	}
	return strs
}

// TestWriteStream_Incremental asserts that each element is encoded before the
// next is requested: a single reused value must encode correctly, and output
// must keep pace with the source rather than accumulate.
func TestWriteStream_Incremental(t *testing.T) {
	const (
		count      = 2000
		maxPending = 8 << 10 // allows for the write buffer and one element
	)

	var out bytes.Buffer
	table := collectAllocations(t, count)
	tableSize := len(encodedTable(t, collectAllocations(t, count)))

	reused := newAllocation(0)
	elementSize := encodedSize(t, newAllocation(0))
	err := opencost.NewAllocationSetWriteStream(table, &out).Stream(&opencost.AllocationSetSource{
		Allocations: bstream.MapSource[string, *opencost.Allocation]{
			Len: count,
			All: func(yield func(string, *opencost.Allocation) bool) {
				for i := range count {
					if pending := tableSize + i*elementSize - out.Len(); pending > maxPending {
						t.Fatalf("%d bytes are pending after %d elements, want at most %d", pending, i, maxPending)
					}

					next := newAllocation(i)
					reused.Name, reused.Properties, reused.CPUCost = next.Name, next.Properties, next.CPUCost
					if !yield(reused.Name, reused) {
						return
					}
				}
			},
		},
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}

	got := new(opencost.AllocationSet)
	if err := got.UnmarshalBinary(out.Bytes()); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if got.Length() != count {
		t.Fatalf("decoded %d allocations, want %d", got.Length(), count)
	}
	for i := range count {
		if want := newAllocation(i); !reflect.DeepEqual(got.Get(want.Name), want) {
			t.Fatalf("allocation %d differs from the one written", i)
		}
	}
}

// encodedTable returns the encoding of a string table, consuming it.
func encodedTable(t *testing.T, table *stringtable.PrepassStringTableWriter) []byte {
	t.Helper()

	ctx := opencost.NewEncodingContext(nil)
	table.WriteSortedTo(ctx.Buffer)
	return ctx.ToBytes()
}

// encodedSize returns the size of an allocation encoded with a string table.
func encodedSize(t *testing.T, alloc *opencost.Allocation) int {
	t.Helper()

	var out bytes.Buffer
	ctx := opencost.NewEncodingContextFromWriter(&out, stringtable.NewPrepassStringTableWriter())
	if err := alloc.MarshalBinaryWithContext(ctx); err != nil {
		t.Fatal(err)
	}
	if err := ctx.Buffer.Flush(); err != nil {
		t.Fatal(err)
	}
	return out.Len()
}

func TestWriteStream_SourceErrors(t *testing.T) {
	errSource := errors.New("parquet read failed")
	tags := slices.Values([]string{"a", "b"})

	tests := map[string]struct {
		source *streamfeed.FeedSource
		want   []string // substrings of the error
	}{
		"nil source":      {want: []string{"Feed", "nil"}},
		"too few":         {source: &streamfeed.FeedSource{Tags: bstream.SliceSource[string]{Len: 3, All: tags}}, want: []string{"Feed.Tags", "got 2"}},
		"too many":        {source: &streamfeed.FeedSource{Tags: bstream.SliceSource[string]{Len: 1, All: tags}}, want: []string{"Feed.Tags", "more than"}},
		"negative length": {source: &streamfeed.FeedSource{Tags: bstream.SliceSource[string]{Len: -1, All: tags}}, want: []string{"Feed.Tags", "invalid length"}},
		"missing iterator": {source: &streamfeed.FeedSource{Meta: bstream.MapSource[string, string]{Len: 1}},
			want: []string{"Feed.Meta", "got 0"}},
		"iterator error": {source: &streamfeed.FeedSource{Tags: bstream.SliceSource[string]{Len: 9, All: tags, Err: func() error { return errSource }}},
			want: []string{"Feed.Tags", errSource.Error()}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := streamfeed.NewFeedWriteStream(io.Discard).Stream(tt.source)
			if err == nil {
				t.Fatal("Stream() = nil, want an error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("Stream() = %q, want it to contain %q", err, want)
				}
			}
			if name == "iterator error" && !errors.Is(err, errSource) {
				t.Errorf("Stream() = %v, want it to wrap the source's error", err)
			}
		})
	}
}

func TestWriteStream_StringTableErrors(t *testing.T) {
	source := func() *opencost.AllocationSetSource {
		return &opencost.AllocationSetSource{Allocations: allocations(2), FromSource: "test"}
	}

	t.Run("nil table", func(t *testing.T) {
		var out bytes.Buffer
		err := opencost.NewAllocationSetWriteStream(nil, &out).Stream(source())
		if err == nil || !strings.Contains(err.Error(), "string table") {
			t.Errorf("Stream() = %v, want a string table error", err)
		}
		if out.Len() != 0 {
			t.Errorf("wrote %d bytes without a string table", out.Len())
		}
	})

	t.Run("string missing from a field", func(t *testing.T) {
		err := opencost.NewAllocationSetWriteStream(collectAllocations(t, 2), io.Discard).Stream(source())
		if err == nil || !strings.Contains(err.Error(), `"test"`) {
			t.Errorf("Stream() = %v, want it to name the missing string", err)
		}
	})

	t.Run("string missing from an element", func(t *testing.T) {
		err := opencost.NewAllocationSetWriteStream(collectAllocations(t, 1, "test", "alloc-1"), io.Discard).Stream(source())
		if err == nil || !strings.Contains(err.Error(), `"namespace-1"`) {
			t.Errorf("Stream() = %v, want it to name the missing string", err)
		}
	})

	t.Run("reused stream", func(t *testing.T) {
		stream := opencost.NewAllocationSetWriteStream(collectAllocations(t, 2, "test", ""), io.Discard)
		if err := stream.Stream(source()); err != nil {
			t.Fatalf("first Stream() = %v", err)
		}
		if err := stream.Stream(source()); err == nil {
			t.Error("second Stream() = nil, want an error")
		}
	})
}

// TestWriteStream_WriteError asserts that write failures are returned, and that
// a failed destination stops a long source early.
func TestWriteStream_WriteError(t *testing.T) {
	const count = 1_000_000

	for _, limit := range []int{0, 5000} {
		yielded := 0
		err := streamfeed.NewFeedWriteStream(&limitedWriter{limit: limit}).Stream(&streamfeed.FeedSource{
			Tags: bstream.SliceSource[string]{Len: count, All: func(yield func(string) bool) {
				for yielded < count {
					yielded++
					if !yield("0123456789") {
						return
					}
				}
			}},
		})
		if !errors.Is(err, errWriteFailed) {
			t.Errorf("limit %d: Stream() = %v, want %v", limit, err, errWriteFailed)
		}
		if yielded > 2000 {
			t.Errorf("limit %d: source yielded %d elements after the writer failed", limit, yielded)
		}
	}

	// a payload smaller than the write buffer only fails on the final flush
	err := streamfeed.NewFeedWriteStream(&limitedWriter{}).Stream(&streamfeed.FeedSource{Name: "n"})
	if !errors.Is(err, errWriteFailed) {
		t.Errorf("small payload: Stream() = %v, want %v", err, errWriteFailed)
	}
}
