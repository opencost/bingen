package types

import (
	"go/ast"
	"os"
	"path/filepath"
	"strings"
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

func TestParseDecl(t *testing.T) {
	ts, err := ParseDecl("package p; type Age int")
	if err != nil {
		t.Fatalf("ParseDecl: %v", err)
	}
	if ts.Name.Name != "Age" {
		t.Fatalf("type name = %q, want Age", ts.Name.Name)
	}
}

func TestParseDeclErrors(t *testing.T) {
	tests := []struct {
		name    string
		code    string
		wantErr string
	}{
		{"syntax error", "package p; type Age", "failed to parse decl code"},
		{"two declarations", "package p; type A int; type B int", "single type declaration"},
		{"no declarations", "package p", "single type declaration"},
		{"not a general declaration", "package p; func f() {}", "GenDecl"},
		{"not a type declaration", "package p; var x int", "not a type"},
		{"several type specs", "package p; type (A int; B int)", "single type spec"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts, err := ParseDecl(tt.code)
			if err == nil {
				t.Fatalf("expected an error, got %+v", ts)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestCreatePtrVariants(t *testing.T) {
	inner := NewBasicType("", "int", TypeInt, false, false)

	basic := NewBasicType("", "Widget", TypeStruct, false, false)
	if basic.FullName() != "Widget" {
		t.Fatalf("FullName = %q, want Widget", basic.FullName())
	}

	slice := &SliceType{BasicType: NewBasicType("", "[]int", TypeSlice, false, false), InnerType: inner}
	sp, ok := slice.CreatePtr().(*SliceType)
	if !ok || !sp.IsPtr() || sp.InnerType != inner || slice.IsPtr() {
		t.Fatalf("unexpected slice pointer %+v (original ptr=%v)", sp, slice.IsPtr())
	}

	m := &MapType{BasicType: NewBasicType("", "map[int]int", TypeMap, false, false), KeyType: inner, ValueType: inner}
	mp, ok := m.CreatePtr().(*MapType)
	if !ok || !mp.IsPtr() || mp.KeyType != inner || mp.ValueType != inner || m.IsPtr() {
		t.Fatalf("unexpected map pointer %+v (original ptr=%v)", mp, m.IsPtr())
	}

	alias := &AliasType{BasicType: NewBasicType("", "Age", TypeAlias, false, false), Alias: inner}
	ap, ok := alias.CreatePtr().(*AliasType)
	if !ok || !ap.IsPtr() || ap.Alias != inner {
		t.Fatalf("unexpected alias pointer %+v", ap)
	}
}

func TestToFieldOpts(t *testing.T) {
	field := func(opts ...string) *meta.Annotation {
		a := &meta.Annotation{Command: meta.AnnotationField, Options: map[string]bool{}}
		for _, o := range opts {
			a.Options[o] = true
		}
		return a
	}

	t.Run("nil annotation", func(t *testing.T) {
		if _, err := toFieldOpts(nil); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("wrong command", func(t *testing.T) {
		if _, err := toFieldOpts(&meta.Annotation{Command: "generate"}); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("option without equals", func(t *testing.T) {
		if _, err := toFieldOpts(field("default")); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("bad version", func(t *testing.T) {
		if _, err := toFieldOpts(field("version=zzz")); err == nil {
			t.Fatal("expected an error")
		}
	})
	t.Run("ignore", func(t *testing.T) {
		opts, err := toFieldOpts(field("ignore"))
		if err != nil || !opts.Ignore {
			t.Fatalf("opts = %+v, err = %v; want Ignore set", opts, err)
		}
	})
	t.Run("version and default", func(t *testing.T) {
		opts, err := toFieldOpts(field("version=2", "default = 15"))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if opts.Version != 2 || opts.Default != "15" || opts.Ignore {
			t.Fatalf("opts = %+v, want version 2, default 15", opts)
		}
	})
	t.Run("no options", func(t *testing.T) {
		opts, err := toFieldOpts(field())
		if err != nil || opts.Version != 0 || opts.Default != "" || opts.Ignore {
			t.Fatalf("opts = %+v, err = %v; want zero value", opts, err)
		}
	})
}

func TestNewTypeCollectionInvalidDefinitionPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic for an unparseable type definition")
		}
	}()

	NewTypeCollection(&meta.BingenAnnotated{
		Definitions: []*meta.TypeDefinition{{Package: "github.com/x/shared", Name: "Bad", Type: "["}},
	})
}

func writeFixture(t *testing.T, src string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "fixture.go"), []byte(src), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return dir
}

const fullFixture = `package p

import "time"

// @bingen:import:time
// @bingen:define[[]float64]:github.com/x/shared.FloatList
// @bingen:set[name=Main,version=2]
// @bingen:generate[streamable,stringtable]:Widget
// @bingen:generate:Label
// @bingen:generate:Shape
// @bingen:end

type Shape interface{ Area() float64 }

type Label string

type Unannotated struct{ X int }

type Embedded struct{}

type Widget struct {
	Name   string
	Ptrs   []*int
	Keys   map[*string]*int
	Label  *Label
	When   time.Duration
	Floats shared.FloatList
	Ch     chan int
	Skip   int //@bingen:field[ignore]
	A, B   int //@bingen:field[version=2, default=5]
	Embedded
}
`

func TestLoadTypes(t *testing.T) {
	tc, err := LoadTypes(writeFixture(t, fullFixture), "p", 1)
	if err != nil {
		t.Fatalf("LoadTypes: %v", err)
	}

	generated := tc.Types()
	if len(generated) != 1 || generated[0].Name() != "Widget" {
		t.Fatalf("Types() = %v, want exactly Widget", generated)
	}

	widget, ok := generated[0].(*StructType)
	if !ok {
		t.Fatalf("Widget is %T, want *StructType", generated[0])
	}
	if !widget.Opts.IsStreamable || !widget.Opts.IsGenerateStringTable || widget.Opts.IsPreProcess {
		t.Fatalf("unexpected options: %+v", widget.Opts)
	}
	if widget.Opts.SetName != "Main" || widget.Opts.SetVersion != 2 {
		t.Fatalf("set = %s/%d, want Main/2", widget.Opts.SetName, widget.Opts.SetVersion)
	}

	var names []string
	for _, f := range widget.Fields {
		names = append(names, f.Name)
	}
	if got, want := strings.Join(names, ","), "Name,Ptrs,Keys,Label,When,Floats,Ch,A,B"; got != want {
		t.Fatalf("fields = %s, want %s", got, want)
	}

	ptrs := widget.Fields[1].Type.(*SliceType)
	if !ptrs.InnerType.IsPtr() || ptrs.Name() != "[]*int" {
		t.Fatalf("Ptrs = %s (inner ptr %v), want []*int", ptrs.Name(), ptrs.InnerType.IsPtr())
	}

	keys := widget.Fields[2].Type.(*MapType)
	if !keys.KeyType.IsPtr() || !keys.ValueType.IsPtr() || keys.Name() != "map[*string]*int" {
		t.Fatalf("Keys = %s, want map[*string]*int", keys.Name())
	}

	if label := widget.Fields[3].Type; !label.IsPtr() || label.Name() != "Label" {
		t.Fatalf("Label = %s (ptr %v), want a pointer to Label", label.Name(), label.IsPtr())
	}

	if opts := widget.Fields[8].Opts; opts == nil || opts.Version != 2 || opts.Default != "5" {
		t.Fatalf("field B opts = %+v, want version 2 default 5", opts)
	}

	if got := tc.Imports(); len(got) != 2 {
		t.Fatalf("Imports() = %v, want time and shared", got)
	}
	if sets := tc.VersionSets(); len(sets) != 1 || sets[0].Name() != "Main" {
		t.Fatalf("VersionSets() = %v, want only Main", sets)
	}
}

func TestLoadTypesErrors(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "annotation error",
			src:  "package p\n// @bingen:set[name=One]\n// @bingen:set[name=Two]\n",
		},
		{
			name: "invalid field annotation",
			src:  "package p\n// @bingen:generate:Widget\ntype Widget struct {\n\tA int //@bingen:field[version=abc]\n}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tc, err := LoadTypes(writeFixture(t, tt.src), "p", 1)
			if err == nil {
				t.Fatalf("expected an error, got %v", tc)
			}
		})
	}
}

func TestLoadTypesMissingDirectoryPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected a panic when the directory cannot be parsed")
		}
	}()

	_, _ = LoadTypes(filepath.Join(t.TempDir(), "does-not-exist"), "p", 1)
}

func TestBasicTypeAccessors(t *testing.T) {
	plain := NewBasicType("pkg", "Thing", TypeStruct, false, false)
	if plain.TypeName() != "Thing" || plain.Code() != TypeStruct {
		t.Fatalf("TypeName/Code = %q/%d, want Thing/%d", plain.TypeName(), plain.Code(), TypeStruct)
	}
	if plain.IsMap() || plain.IsArray() || plain.IsPtr() || plain.IsInterface() || plain.IsNilable() {
		t.Fatal("a plain struct must not report map, array, pointer, interface or nilable")
	}

	ptr := plain.CreatePtr()
	if ptr.TypeName() != "*Thing" || !ptr.IsPtr() || !ptr.IsNilable() {
		t.Fatalf("pointer TypeName = %q ptr=%v nilable=%v", ptr.TypeName(), ptr.IsPtr(), ptr.IsNilable())
	}

	if m := NewBasicType("", "map[int]int", TypeMap, false, false); !m.IsMap() || !m.IsNilable() {
		t.Fatal("a map must be a map and nilable")
	}
	if s := NewBasicType("", "[]int", TypeSlice, false, false); !s.IsArray() || !s.IsNilable() {
		t.Fatal("a slice must be an array and nilable")
	}
	if i := NewBasicType("", "Shape", TypeInterface, false, true); !i.IsInterface() || !i.IsNilable() {
		t.Fatal("an interface must be an interface and nilable")
	}
}

const referenceFixture = `package p

// @bingen:generate:Widget
// @bingen:set[name=Versioned]
// @bingen:generate:Gadget
// @bingen:end

type Widget struct {
	Later    Gadget
	LaterPtr *Gadget
	Unknown  Mystery
	Any      interface{}
}

type Gadget struct {
	N int
}
`

func TestLoadTypesReferences(t *testing.T) {
	tc, err := LoadTypes(writeFixture(t, referenceFixture), "p", 5)
	if err != nil {
		t.Fatalf("LoadTypes: %v", err)
	}

	byName := map[string]*StructType{}
	for _, gt := range tc.Types() {
		byName[gt.Name()] = gt.(*StructType)
	}
	widget, gadget := byName["Widget"], byName["Gadget"]
	if widget == nil || gadget == nil {
		t.Fatalf("expected both Widget and Gadget, got %v", byName)
	}

	// a set without an explicit version inherits the default supplied to LoadTypes
	if gadget.Opts.SetVersion != 5 {
		t.Fatalf("Gadget version = %d, want the default of 5", gadget.Opts.SetVersion)
	}
	if widget.Opts.SetName != "default" || widget.Opts.SetVersion != 5 {
		t.Fatalf("Widget set = %s/%d, want default/5", widget.Opts.SetName, widget.Opts.SetVersion)
	}

	// Widget is registered before Gadget, so Gadget fields are unresolved references
	later, ok := widget.Fields[0].Type.(*ReferenceType)
	if !ok {
		t.Fatalf("Later is %T, want *ReferenceType", widget.Fields[0].Type)
	}
	if resolved := later.Resolve(); resolved != gadget {
		t.Fatalf("Later resolved to %v, want the Gadget struct", resolved)
	}

	laterPtr := widget.Fields[1].Type.(*ReferenceType)
	if resolved := laterPtr.Resolve(); resolved == nil || !resolved.IsPtr() || resolved.Name() != "Gadget" {
		t.Fatalf("LaterPtr resolved to %v, want a pointer to Gadget", resolved)
	}

	unknown := widget.Fields[2].Type.(*ReferenceType)
	if resolved := unknown.Resolve(); resolved != nil {
		t.Fatalf("Unknown resolved to %v, want nil", resolved)
	}

	if _, ok := widget.Fields[3].Type.(*InterfaceType); !ok {
		t.Fatalf("Any is %T, want *InterfaceType", widget.Fields[3].Type)
	}
}
