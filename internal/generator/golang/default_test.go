package golang

import (
	"testing"

	"github.com/opencost/bingen/internal/types"
)

// TestDefault asserts that a type has the same default whether it is declared
// before the struct that uses it, or after, when it is only known by reference.
func TestDefault(t *testing.T) {
	named := func(name string, code uint8) *types.BasicType {
		return types.NewBasicType("", name, code, false, false)
	}
	alias := func(name string, of types.GenType) types.GenType {
		return &types.AliasType{BasicType: named(name, types.TypeAlias), Alias: of}
	}
	reference := func(to types.GenType) types.GenType {
		return &types.ReferenceType{
			BasicType: named(to.Name(), types.TypeReference),
			Resolve:   func() types.GenType { return to },
		}
	}

	str := types.BasicTypes[types.TypeString]
	label := alias("Label", str)

	tests := map[string]struct {
		t    types.GenType
		def  string
		want string
	}{
		"string alias":               {t: label, want: `Label("")`},
		"string alias with default":  {t: label, def: "foo", want: `Label("foo")`},
		"numeric alias":              {t: alias("Age", types.BasicTypes[types.TypeInt]), want: "Age(int(0))"},
		"numeric alias with default": {t: alias("Age", types.BasicTypes[types.TypeInt]), def: "5", want: "Age(int(5))"},
		"string alias with cast":     {t: label, def: `Label("foo")`, want: `Label("foo")`},
		"numeric alias with cast":    {t: alias("Age", types.BasicTypes[types.TypeInt]), def: "Age(5)", want: "Age(5)"},
		// a string default is literal text, so only a quoted argument makes it a conversion
		"string alias with unquoted cast": {t: label, def: "Label(foo)", want: `Label("Label(foo)")`},
		"string alias with partial cast":  {t: label, def: `Label("a") + Label("b")`, want: `Label("Label(\"a\") + Label(\"b\")")`},
		"string alias of alias with cast": {t: alias("Title", label), def: `Title("foo")`, want: `Title("foo")`},
		"string alias of alias, unquoted": {t: alias("Title", reference(label)), def: "Title(foo)", want: `Title(Label("Title(foo)"))`},
		"slice alias":                     {t: alias("Tags", &types.SliceType{BasicType: named("[]string", types.TypeSlice), InnerType: str}), want: "Tags(nil)"},
		"alias of a later alias":          {t: alias("Title", reference(label)), want: `Title(Label(""))`},
		"struct":                          {t: &types.StructType{BasicType: named("Inner", types.TypeStruct)}, want: "Inner{}"},
		"interface": {t: &types.InterfaceType{BasicType: types.NewBasicType("", "Shape", types.TypeInterface, false, true)},
			want: "nil"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			opts := &types.FieldOpts{Version: 2, Default: tt.def}

			for declared, typ := range map[string]types.GenType{"before": tt.t, "after": reference(tt.t)} {
				if got := NewGoBackend().Default(typ, opts); got != tt.want {
					t.Errorf("declared %s use: Default() = %s, want %s", declared, got, tt.want)
				}
			}
		})
	}

	// the kind of an external type is unknown, so T{} may not be valid for it
	external := &types.ReferenceType{
		BasicType: named("net.IP", types.TypeReference),
		Resolve:   func() types.GenType { return nil },
	}
	if got, want := NewGoBackend().Default(external, nil), "*new(net.IP)"; got != want {
		t.Errorf("external type: Default() = %s, want %s", got, want)
	}
}
