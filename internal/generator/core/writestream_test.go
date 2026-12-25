package core

import (
	"testing"

	"github.com/opencost/bingen/internal/types"
)

func TestSourceCollection(t *testing.T) {
	named := func(name string, code uint8) *types.BasicType {
		return types.NewBasicType("", name, code, false, false)
	}
	alias := func(name string, of types.GenType) *types.AliasType {
		return &types.AliasType{BasicType: named(name, types.TypeAlias), Alias: of}
	}
	// a type declared after the struct that uses it, which keeps the pointer-ness of the reference
	later := func(to types.GenType, ptr bool) types.GenType {
		return &types.ReferenceType{
			BasicType: types.NewBasicType("", to.Name(), types.TypeReference, ptr, false),
			Resolve: func() types.GenType {
				if ptr {
					return to.CreatePtr()
				}
				return to
			},
		}
	}

	str := types.BasicTypes[types.TypeString]
	strs := &types.SliceType{BasicType: named("[]string", types.TypeSlice), InnerType: str}
	attrs := &types.MapType{BasicType: named("map[string]string", types.TypeMap), KeyType: str, ValueType: str}
	tags := alias("Tags", strs)

	tests := map[string]struct {
		t    types.GenType
		want types.GenType // nil when the field is provided as a single value
	}{
		"slice":                        {t: strs, want: strs},
		"string":                       {t: str},
		"pointer to a slice":           {t: strs.CreatePtr()},
		"alias of a slice":             {t: tags, want: strs},
		"alias of an alias":            {t: alias("MoreTags", tags), want: strs},
		"alias of an alias of a map":   {t: alias("MoreAttrs", alias("Attrs", attrs)), want: attrs},
		"alias of a later alias":       {t: alias("MoreTags", later(tags, false)), want: strs},
		"later alias of an alias":      {t: later(alias("MoreTags", tags), false), want: strs},
		"pointer to an alias":          {t: tags.CreatePtr()},
		"alias of a pointer to alias":  {t: alias("TagsPtr", tags.CreatePtr())},
		"alias of a later pointer":     {t: alias("TagsPtr", later(tags, true))},
		"alias of a pointer to slice":  {t: alias("PtrTags", strs.CreatePtr()), want: strs.CreatePtr()},
		"alias of an alias of non-col": {t: alias("Name", alias("Label", str))},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := SourceCollection(tt.t)
			if want := tt.want != nil; ok != want {
				t.Fatalf("SourceCollection() streamed = %t, want %t", ok, want)
			}
			if ok && (got.Code() != tt.want.Code() || got.Name() != tt.want.Name() || got.IsPtr() != tt.want.IsPtr()) {
				t.Errorf("SourceCollection() = %s (pointer %t), want %s (pointer %t)", got.Name(), got.IsPtr(), tt.want.Name(), tt.want.IsPtr())
			}
		})
	}
}
