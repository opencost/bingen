package types

import (
	"go/ast"
	"testing"

	"github.com/opencost/bingen/internal/meta"
)

func TestDefinitionToAst(t *testing.T) {
	td := &meta.TypeDefinition{
		Package: "github.com/opencost/bingen/shared",
		Name:    "FloatList",
		Type:    "[]float64",
	}

	if td.PackageSelector() != "shared" {
		t.Fatalf("PackageShort() should return 'shared'. Got: %s", td.PackageSelector())
	}

	if td.FullName() != "shared.FloatList" {
		t.Fatalf("FullName() should return 'shared.FloatList'. Got: %s", td.FullName())
	}

	typeSpec, err := ParseDefined(td)
	if err != nil {
		t.Fatal(err)
	}

	if typeSpec.Name.Name != "FloatList" {
		t.Fatalf("Expected type name to equal 'FloatList'. Got: %s", typeSpec.Name.Name)
	}

	sliceType, ok := typeSpec.Type.(*ast.ArrayType)
	if !ok {
		t.Fatalf("Expected the type to be a slice/array. Instead got: %T", typeSpec.Type)
	}

	ident, ok := sliceType.Elt.(*ast.Ident)
	if !ok {
		t.Fatalf("Expected the inner type to be an ident. Instead got: %T", sliceType.Elt)
	}

	if ident.Name != "float64" {
		t.Fatalf("Expected the inner type to be float64. Got: %s", ident.Name)
	}
}

func TestUnderlying(t *testing.T) {
	intT := BasicTypes[TypeInt]
	slice := &SliceType{
		BasicType: NewBasicType("", "[]string", TypeSlice, false, false),
		InnerType: BasicTypes[TypeString],
	}
	inner := &StructType{BasicType: NewBasicType("", "Inner", TypeStruct, false, false)}
	alias := func(name string, of GenType) *AliasType {
		return &AliasType{BasicType: NewBasicType("", name, TypeAlias, false, false), Alias: of}
	}
	innerAlias := alias("InnerAlias", inner)
	reference := func(name string, to GenType) *ReferenceType {
		return &ReferenceType{
			BasicType: NewBasicType("", name, TypeReference, false, false),
			Resolve:   func() GenType { return to },
		}
	}
	external := reference("time.Time", nil)

	cases := []struct {
		name string
		in   GenType
		want GenType
	}{
		{"non-alias", intT, intT},
		{"alias of primitive", alias("Age", intT), intT},
		{"alias of slice", alias("Tags", slice), slice},
		{"alias of alias", alias("OuterAlias", innerAlias), inner},
		// a pointer to an alias resolves to the alias's target; callers check the
		// pointer through t.IsNilable() before unwrapping
		{"pointer to alias", innerAlias.CreatePtr(), inner},
		// types declared after they are used are references to the type
		{"reference to alias", reference("InnerAlias", innerAlias), inner},
		{"alias of reference", alias("OuterAlias", reference("InnerAlias", innerAlias)), inner},
		{"reference to struct", reference("Inner", inner), inner},
		{"external reference", external, external},
		{"alias of external reference", alias("Stamp", external), external},
	}

	for _, tc := range cases {
		if got := Underlying(tc.in); got != tc.want {
			t.Errorf("%s: Underlying = %s, want %s", tc.name, got.Name(), tc.want.Name())
		}
	}
}
