package meta

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// parsePackages builds the package map LoadAnnotations expects from a set of source files.
//
//nolint:staticcheck // ast.Package is what LoadAnnotations accepts.
func parsePackages(t *testing.T, sources ...string) map[string]*ast.Package {
	t.Helper()

	fset := token.NewFileSet()
	files := map[string]*ast.File{}
	for i, src := range sources {
		name := string(rune('a'+i)) + ".go"
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files[name] = f
	}

	return map[string]*ast.Package{"p": {Name: "p", Files: files}}
}

func mustLoad(t *testing.T, defaultVersion uint8, sources ...string) *BingenAnnotated {
	t.Helper()

	got, err := LoadAnnotations(parsePackages(t, sources...), defaultVersion)
	if err != nil {
		t.Fatalf("LoadAnnotations: %v", err)
	}
	return got
}

func TestTypeDefinitionNames(t *testing.T) {
	td := &TypeDefinition{Package: "github.com/x/shared", Name: "Age", Type: "int"}
	if got := td.PackageSelector(); got != "shared" {
		t.Fatalf("PackageSelector = %q, want shared", got)
	}
	if got := td.FullName(); got != "shared.Age" {
		t.Fatalf("FullName = %q, want shared.Age", got)
	}

	// a package path without any slash is its own selector
	bare := &TypeDefinition{Package: "shared", Name: "Age"}
	if got := bare.PackageSelector(); got != "shared" {
		t.Fatalf("PackageSelector = %q, want shared", got)
	}
}

func TestLoadAnnotations_DefaultSet(t *testing.T) {
	got := mustLoad(t, 7, `package p
// @bingen:generate[streamable]:Widget
// @bingen:generate:Gadget
// @bingen:field[ignore]
`)

	if len(got.VersionSets) != 1 {
		t.Fatalf("got %d version sets, want 1", len(got.VersionSets))
	}
	set := got.VersionSets[0]
	if set.Name() != AnnotationDefaultSetName {
		t.Fatalf("Name = %q, want %q", set.Name(), AnnotationDefaultSetName)
	}
	if set.Version() != 7 {
		t.Fatalf("Version = %d, want the supplied default of 7", set.Version())
	}
	if !set.IsGenerate("Widget") || !set.IsGenerate("Gadget") {
		t.Fatal("expected Widget and Gadget to be generated")
	}
	if set.IsGenerate("Other") {
		t.Fatal("did not expect Other to be generated")
	}
	if !set.IsAnnotation(AnnotationGenerate, "Widget") {
		t.Fatal("IsAnnotation(generate, Widget) = false")
	}
	if set.IsAnnotation("nosuchcommand", "Widget") {
		t.Fatal("IsAnnotation for an unknown command should be false")
	}
	if !set.IsCommandOption(AnnotationGenerate, "Widget", AnnotationOptionStreamable) {
		t.Fatal("expected Widget to be streamable")
	}
	if set.IsCommandOption(AnnotationGenerate, "Gadget", AnnotationOptionStreamable) {
		t.Fatal("did not expect Gadget to be streamable")
	}
	if set.IsCommandOption(AnnotationGenerate, "Missing", AnnotationOptionStreamable) {
		t.Fatal("unknown target should have no options")
	}
	if set.IsCommandOption("nosuchcommand", "Widget", AnnotationOptionStreamable) {
		t.Fatal("unknown command should have no options")
	}
}

func TestLoadAnnotations_NamedSetsAreSorted(t *testing.T) {
	got := mustLoad(t, 1, `package p
// @bingen:set[name=Zeta,version=3]
// @bingen:generate:Z
// @bingen:end
// @bingen:set[name=Alpha, version=2]
// @bingen:generate:A
// @bingen:end
`)

	if len(got.VersionSets) != 2 {
		t.Fatalf("got %d version sets, want 2", len(got.VersionSets))
	}
	if got.VersionSets[0].Name() != "Alpha" || got.VersionSets[0].Version() != 2 {
		t.Fatalf("first set = %s/%d, want Alpha/2", got.VersionSets[0].Name(), got.VersionSets[0].Version())
	}
	if got.VersionSets[1].Name() != "Zeta" || got.VersionSets[1].Version() != 3 {
		t.Fatalf("second set = %s/%d, want Zeta/3", got.VersionSets[1].Name(), got.VersionSets[1].Version())
	}
}

func TestLoadAnnotations_SetWithoutVersionInheritsZero(t *testing.T) {
	got := mustLoad(t, 9, `package p
// @bingen:set[name=Only]
// @bingen:generate:A
// @bingen:end
`)
	if v := got.VersionSets[0].Version(); v != 0 {
		t.Fatalf("Version = %d, want 0 so the caller can apply its default", v)
	}
}

func TestLoadAnnotations_SetPopsDefaultSet(t *testing.T) {
	got := mustLoad(t, 4, `package p
// @bingen:generate:First
// @bingen:set[name=Named,version=2]
// @bingen:generate:Second
// @bingen:end
`)

	if len(got.VersionSets) != 2 {
		t.Fatalf("got %d version sets, want 2", len(got.VersionSets))
	}
	byName := map[string]bool{}
	for _, s := range got.VersionSets {
		byName[s.Name()] = s.IsGenerate("First") || s.IsGenerate("Second")
	}
	if !byName[AnnotationDefaultSetName] || !byName["Named"] {
		t.Fatalf("expected both the default and named sets to hold annotations, got %v", byName)
	}
}

func TestLoadAnnotations_ImportsAreDeduplicated(t *testing.T) {
	got := mustLoad(t, 1,
		`package p
// @bingen:import:github.com/x/one
// @bingen:import:github.com/x/two
`,
		`package p
// @bingen:import:github.com/x/one
`)

	if len(got.Imports) != 2 {
		t.Fatalf("Imports = %v, want 2 unique imports", got.Imports)
	}
}

func TestLoadAnnotations_Define(t *testing.T) {
	got := mustLoad(t, 1, `package p
// @bingen:define[[]float64]:github.com/x/shared.FloatList
// @bingen:import:github.com/x/shared
`)

	if len(got.Definitions) != 1 {
		t.Fatalf("Definitions = %v, want 1", got.Definitions)
	}
	def := got.Definitions[0]
	if def.Package != "github.com/x/shared" || def.Name != "FloatList" || def.Type != "[]float64" {
		t.Fatalf("unexpected definition: %+v", def)
	}
	// a define auto-imports its package, and an explicit import is not duplicated
	if len(got.Imports) != 1 || got.Imports[0] != "github.com/x/shared" {
		t.Fatalf("Imports = %v, want exactly the shared package", got.Imports)
	}
}

func TestLoadAnnotations_Errors(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		wantErr string
	}{
		{
			name:    "define without a type separator",
			src:     "package p\n// @bingen:define[int]:NoDotHere\n",
			wantErr: "failed to parse package and type",
		},
		{
			name:    "define without an alias type",
			src:     "package p\n// @bingen:define:github.com/x/shared.Age\n",
			wantErr: "exactly one alias type option",
		},
		{
			name:    "define with several alias types",
			src:     "package p\n// @bingen:define[int, string]:github.com/x/shared.Age\n",
			wantErr: "exactly one alias type option",
		},
		{
			name:    "set nested in a set",
			src:     "package p\n// @bingen:set[name=One]\n// @bingen:set[name=Two]\n",
			wantErr: "inside existing set scope",
		},
		{
			name:    "set without a name",
			src:     "package p\n// @bingen:set[version=2]\n",
			wantErr: "failed to parse name",
		},
		{
			name:    "set with no options at all",
			src:     "package p\n// @bingen:set\n",
			wantErr: "failed to parse name",
		},
		{
			name:    "set option without an equals sign",
			src:     "package p\n// @bingen:set[name]\n",
			wantErr: "failed to parse set option",
		},
		{
			name:    "set with a non-numeric version",
			src:     "package p\n// @bingen:set[name=One,version=abc]\n",
			wantErr: "illegal version value",
		},
		{
			name:    "set with a version that overflows uint8",
			src:     "package p\n// @bingen:set[name=One,version=300]\n",
			wantErr: "illegal version value",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := LoadAnnotations(parsePackages(t, tt.src), 1)
			if err == nil {
				t.Fatalf("expected an error, got %+v", got)
			}
			if got != nil {
				t.Fatalf("expected a nil result on error, got %+v", got)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadAnnotations_ContextualCommandsAreIgnored(t *testing.T) {
	got := mustLoad(t, 1, `package p
type Widget struct {
	Count int //@bingen:field[version=2]
}
`)

	if len(got.VersionSets) != 0 {
		t.Fatalf("expected field annotations not to create a set, got %d", len(got.VersionSets))
	}
}

func TestLoadAnnotations_NoPackages(t *testing.T) {
	got, err := LoadAnnotations(nil, 1)
	if err != nil {
		t.Fatalf("LoadAnnotations: %v", err)
	}
	if len(got.VersionSets) != 0 || len(got.Imports) != 0 || len(got.Definitions) != 0 {
		t.Fatalf("expected an empty result, got %+v", got)
	}
}
