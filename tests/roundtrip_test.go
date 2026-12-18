package test

import (
	"bytes"
	"io"
	"reflect"
	"testing"
	"time"

	bstream "github.com/opencost/bingen/pkg/stream"
	"github.com/opencost/bingen/tests/aliasdefault"
	"github.com/opencost/bingen/tests/aliases"
	"github.com/opencost/bingen/tests/aliashook"
	"github.com/opencost/bingen/tests/aliasnil"
	"github.com/opencost/bingen/tests/aliasstruct"
	"github.com/opencost/bingen/tests/containerv2"
	"github.com/opencost/bingen/tests/nested"
	"github.com/opencost/bingen/tests/opencost"
)

// TestEncode_StructAliasPreProcess encodes aliases of a struct with a preprocess
// hook. The hook must modify the caller's original value, as it does for a
// plain struct field, not a copy made for the alias conversion.
func TestEncode_StructAliasPreProcess(t *testing.T) {
	h := &aliashook.Holder{
		In:    aliashook.HookedAlias{Name: "in"},
		Ptr:   &aliashook.HookedAlias{Name: "ptr"},
		List:  []aliashook.HookedAlias{{Name: "a"}, {Name: "b"}},
		Outer: aliashook.OuterHooked{Name: "outer"},
	}

	data, err := h.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}

	touched := map[string]bool{
		"In":      h.In.Touched,
		"Ptr":     h.Ptr.Touched,
		"List[0]": h.List[0].Touched,
		"List[1]": h.List[1].Touched,
		"Outer":   h.Outer.Touched,
	}
	for name, ok := range touched {
		if !ok {
			t.Errorf("%s: preprocess hook did not modify the original value", name)
		}
	}

	// the hook ran before encoding, so the decoded value matches the original
	decoded := new(aliashook.Holder)
	if err := decoded.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if !reflect.DeepEqual(h, decoded) {
		t.Fatalf("round-trip mismatch:\n orig:    %#v\n decoded: %#v", h, decoded)
	}
}

func newAliasStructHolder() *aliasstruct.Holder {
	return &aliasstruct.Holder{
		In:  aliasstruct.InnerAlias{Name: "in", Count: 1},
		Ptr: &aliasstruct.InnerAlias{Name: "ptr", Count: 2},
		List: []aliasstruct.InnerAlias{
			{Name: "a", Count: 3},
			{Name: "b", Count: 4},
		},
		ByKey: map[string]aliasstruct.InnerAlias{
			"k": {Name: "v", Count: 5},
		},
		Outer: aliasstruct.OuterAlias{Name: "outer", Count: 6},
	}
}

// TestRoundTrip_StructAlias encodes and decodes aliases of a struct in every
// position: a field, a pointer, a slice element, a map value, and an alias of
// an alias. Encoding must not call the struct's pointer-receiver marshaller on
// an unaddressable conversion.
func TestRoundTrip_StructAlias(t *testing.T) {
	cases := []struct {
		name string
		orig *aliasstruct.Holder
	}{
		{"populated", newAliasStructHolder()},
		{"nil", &aliasstruct.Holder{In: aliasstruct.InnerAlias{Name: "in"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := tc.orig.MarshalBinary()
			if err != nil {
				t.Fatalf("MarshalBinary: %v", err)
			}

			decoded := new(aliasstruct.Holder)
			if err := decoded.UnmarshalBinary(data); err != nil {
				t.Fatalf("UnmarshalBinary: %v", err)
			}

			if !reflect.DeepEqual(tc.orig, decoded) {
				t.Fatalf("round-trip mismatch:\n orig:    %#v\n decoded: %#v", tc.orig, decoded)
			}
		})
	}
}

// TestStream_StructAlias streams a Holder: struct aliases are yielded whole,
// and slices and maps of them are yielded one element at a time.
func TestStream_StructAlias(t *testing.T) {
	data, err := newAliasStructHolder().MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}

	stream := aliasstruct.NewHolderStream(bytes.NewReader(data))
	defer stream.Close()

	var fields []string
	var values []any
	for fi, v := range stream.Stream() {
		fields = append(fields, fi.Name)
		values = append(values, v.Value)
	}
	if err := stream.Error(); err != nil {
		t.Fatalf("stream error: %v", err)
	}

	wantFields := []string{"In", "Ptr", "List", "List", "ByKey", "Outer"}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("streamed fields = %v, want %v", fields, wantFields)
	}

	wantValues := []any{
		aliasstruct.InnerAlias{Name: "in", Count: 1},
		&aliasstruct.InnerAlias{Name: "ptr", Count: 2},
		aliasstruct.InnerAlias{Name: "a", Count: 3},
		aliasstruct.InnerAlias{Name: "b", Count: 4},
		aliasstruct.InnerAlias{Name: "v", Count: 5},
		aliasstruct.OuterAlias{Name: "outer", Count: 6},
	}
	if !reflect.DeepEqual(values, wantValues) {
		t.Fatalf("streamed values = %#v, want %#v", values, wantValues)
	}
}

// legacyAliasDefaultPayload encodes a version 1 Holder, which predates every
// alias-typed field.
func legacyAliasDefaultPayload(t *testing.T) []byte {
	t.Helper()
	data, err := (&aliasdefault.LegacyHolder{Name: "h"}).MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}
	return data
}

// TestDecode_AliasDefaults decodes a version 1 payload into the version 2
// Holder: each alias-typed field takes its underlying type's default (or the
// explicit default), and nilable underlying types stay nil rather than empty.
// ForwardHolder must decode to the same values.
func TestDecode_AliasDefaults(t *testing.T) {
	want := aliasdefault.Holder{Name: "h", Score: 5, Note: "foo", On: true}

	var got aliasdefault.Holder
	if err := got.UnmarshalBinary(legacyAliasDefaultPayload(t)); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded = %#v, want %#v", got, want)
	}

	var forward aliasdefault.ForwardHolder
	if err := forward.UnmarshalBinary(legacyAliasDefaultPayload(t)); err != nil {
		t.Fatalf("ForwardHolder UnmarshalBinary: %v", err)
	}
	if got := aliasdefault.Holder(forward); !reflect.DeepEqual(got, want) {
		t.Errorf("decoded ForwardHolder = %#v, want %#v", got, want)
	}
}

// TestStream_AliasDefaults streams a version 1 payload through the version 2
// Holder streamer: every alias-typed field yields its default, typed as the
// alias, exactly as its underlying type would.
func TestStream_AliasDefaults(t *testing.T) {
	for name, newStream := range map[string]func(io.Reader) bstream.BingenStream{
		"Holder":        aliasdefault.NewHolderStream,
		"ForwardHolder": aliasdefault.NewForwardHolderStream,
	} {
		t.Run(name, func(t *testing.T) {
			stream := newStream(bytes.NewReader(legacyAliasDefaultPayload(t)))
			defer stream.Close()

			var fields []string
			got := map[string]any{}
			for fi, v := range stream.Stream() {
				fields = append(fields, fi.Name)
				if v == nil {
					got[fi.Name] = nil
					continue
				}
				got[fi.Name] = v.Value
			}
			if err := stream.Error(); err != nil {
				t.Fatalf("stream error: %v", err)
			}

			wantFields := []string{"Name", "Age", "Score", "Label", "Note", "Flag", "On", "Tags", "Attrs", "Ptr"}
			if !reflect.DeepEqual(fields, wantFields) {
				t.Fatalf("streamed fields = %v, want %v", fields, wantFields)
			}

			want := map[string]any{
				"Name":  "h",
				"Age":   aliasdefault.Age(0),
				"Score": aliasdefault.Age(5),
				"Label": aliasdefault.Label(""),
				"Note":  aliasdefault.Label("foo"),
				"Flag":  aliasdefault.Flag(false),
				"On":    aliasdefault.Flag(true),
				"Tags":  nil,
				"Attrs": nil,
				"Ptr":   nil,
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("streamed values = %#v, want %#v", got, want)
			}
		})
	}
}

// TestStream_NilableAlias streams a Holder whose Tags field is an alias of a
// nilable slice (type Tags []string). The encoder writes the slice's nil flag,
// so the streamer must consume it before the length; otherwise the flag is read
// as the length and the trailing Count field is misaligned.
func TestStream_NilableAlias(t *testing.T) {
	cases := []struct {
		name       string
		tags       aliasnil.Tags
		wantFields []string
		wantTags   []string
	}{
		{"populated", aliasnil.Tags{"a", "b"}, []string{"Name", "Tags", "Tags", "Count"}, []string{"a", "b"}},
		{"empty", aliasnil.Tags{}, []string{"Name", "Count"}, nil},
		{"nil", nil, []string{"Name", "Tags", "Count"}, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orig := &aliasnil.Holder{Name: "h", Tags: tc.tags, Count: 7}

			data, err := orig.MarshalBinary()
			if err != nil {
				t.Fatalf("MarshalBinary: %v", err)
			}

			stream := aliasnil.NewHolderStream(bytes.NewReader(data))
			defer stream.Close()

			var fields, tags []string
			var name string
			var count int
			var sawNilTags bool
			for fi, v := range stream.Stream() {
				fields = append(fields, fi.Name)
				switch fi.Name {
				case "Name":
					name = v.Value.(string)
				case "Tags":
					if v == nil {
						sawNilTags = true
						continue
					}
					tags = append(tags, v.Value.(string))
				case "Count":
					count = v.Value.(int)
				}
			}
			if err := stream.Error(); err != nil {
				t.Fatalf("stream error: %v", err)
			}

			if !reflect.DeepEqual(fields, tc.wantFields) {
				t.Fatalf("streamed fields = %v, want %v", fields, tc.wantFields)
			}
			if name != "h" || count != 7 {
				t.Fatalf("Name = %q, Count = %d; want \"h\", 7", name, count)
			}
			if !reflect.DeepEqual(tags, tc.wantTags) {
				t.Fatalf("streamed tags = %v, want %v", tags, tc.wantTags)
			}
			if sawNilTags != (tc.tags == nil) {
				t.Fatalf("nil Tags yielded = %v, want %v", sawNilTags, tc.tags == nil)
			}
		})
	}
}

// TestRoundTrip_Aliases is a wire-level safety net for the generated aliases
// codec: it exercises alias types, maps, pointers, slices, and external define
// types. Encode -> decode must reproduce the original value. This guards the
// generator (template or core backend) against wire regressions.
// TestStream_AliasChain asserts that a collection behind more than one alias is
// streamed one element at a time, as one behind a single alias is.
func TestStream_AliasChain(t *testing.T) {
	tests := map[string]struct {
		in        *nested.Chained
		wantTags  []any // nil for a nil collection
		wantAttrs map[any]any
	}{
		"set": {in: &nested.Chained{Tags: nested.MoreTags{"a", "b"}, Attrs: nested.MoreAttrs{"k": 1}},
			wantTags: []any{"a", "b"}, wantAttrs: map[any]any{"k": 1}},
		"nil": {in: &nested.Chained{}},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			data, err := tt.in.MarshalBinary()
			if err != nil {
				t.Fatalf("MarshalBinary: %v", err)
			}

			stream := nested.NewChainedStream(bytes.NewReader(data))
			defer stream.Close()

			var tags []any
			var attrs map[any]any
			for fi, v := range stream.Stream() {
				if v == nil {
					continue
				}
				switch fi.Name {
				case "Tags":
					tags = append(tags, v.Value)
				case "Attrs":
					if attrs == nil {
						attrs = map[any]any{}
					}
					attrs[v.Index] = v.Value
				}
			}
			if err := stream.Error(); err != nil {
				t.Fatalf("stream error: %v", err)
			}

			if !reflect.DeepEqual(tags, tt.wantTags) || !reflect.DeepEqual(attrs, tt.wantAttrs) {
				t.Errorf("streamed Tags = %v, Attrs = %v; want %v, %v", tags, attrs, tt.wantTags, tt.wantAttrs)
			}
		})
	}
}

func TestRoundTrip_Aliases(t *testing.T) {
	orig := aliases.NewGeneratedParent()

	data, err := orig.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}

	decoded := new(aliases.Parent)
	if err := decoded.UnmarshalBinary(data); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}

	if !reflect.DeepEqual(orig, decoded) {
		t.Fatalf("round-trip mismatch:\n orig:    %+v\n decoded: %+v", orig, decoded)
	}
}

// TestStream_Container exercises the generated streaming decoder at runtime: it
// marshals a Container, then streams its fields back, flattening the Children
// slice one element per yield. This validates the core-generated streamer, not
// just that it compiles.
func TestStream_Container(t *testing.T) {
	value := 2.5
	orig := &containerv2.Container{
		Name:     "box",
		Children: []string{"a", "b", "c"},
		Value:    &value,
	}

	data, err := orig.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}

	stream := containerv2.NewContainerStream(bytes.NewReader(data))
	defer stream.Close()

	var fields []string
	var children []string
	for fi, v := range stream.Stream() {
		fields = append(fields, fi.Name)
		if fi.Name == "Children" && v != nil {
			children = append(children, v.Value.(string))
		}
		if fi.Name == "Value" && v != nil {
			if got := *(v.Value.(*float64)); got != 2.5 {
				t.Errorf("Value = %v, want 2.5", got)
			}
		}
	}
	if err := stream.Error(); err != nil {
		t.Fatalf("stream error: %v", err)
	}

	wantFields := []string{"Name", "Children", "Children", "Children", "oldValue", "Value"}
	if !reflect.DeepEqual(fields, wantFields) {
		t.Fatalf("streamed fields = %v, want %v", fields, wantFields)
	}
	if !reflect.DeepEqual(children, []string{"a", "b", "c"}) {
		t.Fatalf("streamed children = %v, want [a b c]", children)
	}
}

// TestRoundTrip_Opencost is a wire-level safety net for the full opencost codec:
// an AssetSet exercises a string table, a map of interface values
// (map[string]Asset), nested time.Time (via Window), nested structs, and
// pre/post-process hooks. Encode -> decode -> re-encode must succeed and be
// length-stable (the encoded length is deterministic even though map and
// string-table ordering are not).
func TestRoundTrip_Opencost(t *testing.T) {
	start := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	end := time.Date(2023, 1, 3, 0, 0, 0, 0, time.UTC)
	win := opencost.NewWindow(&start, &end)

	orig := opencost.NewAssetSet(start, end,
		opencost.NewCloud("compute", "provider-1", start, end, win),
		opencost.NewDisk("disk-1", "cluster-a", "provider-2", start, end, win),
		opencost.NewNode("node-1", "cluster-a", "provider-3", start, end, win),
	)

	b1, err := orig.MarshalBinary()
	if err != nil {
		t.Fatalf("MarshalBinary: %v", err)
	}

	decoded := new(opencost.AssetSet)
	if err := decoded.UnmarshalBinary(b1); err != nil {
		t.Fatalf("UnmarshalBinary: %v", err)
	}

	b2, err := decoded.MarshalBinary()
	if err != nil {
		t.Fatalf("re-encode MarshalBinary: %v", err)
	}

	if len(b1) != len(b2) {
		t.Fatalf("round-trip encoded length changed: first=%d re-encoded=%d", len(b1), len(b2))
	}
}
