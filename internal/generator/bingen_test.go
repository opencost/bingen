package generator

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencost/bingen/internal/types"
)

const generateFixture = `package widgets

// @bingen:set[name=Widgets,version=2]
// @bingen:generate[streamable]:Widget
// @bingen:generate:Gadget
// @bingen:generate:Label
// @bingen:end

type Label string

type Gadget struct {
	Count int
}

type Widget struct {
	Name   string
	Labels []Label
	Gadget *Gadget
	Counts map[string]int
}
`

func loadFixture(t *testing.T) (string, types.TypeCollection) {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "widgets.go"), []byte(generateFixture), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	tc, err := types.LoadTypes(dir, "widgets", 2)
	if err != nil {
		t.Fatalf("LoadTypes: %v", err)
	}
	return dir, tc
}

func TestGenerateWritesFormattedCodecs(t *testing.T) {
	dir, tc := loadFixture(t)

	Generate(dir, "widgets", "github.com/opencost/bingen/pkg/util", tc)

	out := filepath.Join(dir, "widgets_codecs.go")
	src, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("expected generated file: %v", err)
	}

	// the output must be valid Go
	if _, err := parser.ParseFile(token.NewFileSet(), out, src, parser.AllErrors); err != nil {
		t.Fatalf("generated code does not parse: %v", err)
	}

	got := string(src)
	for _, want := range []string{
		"package widgets",
		"func (target *Widget) MarshalBinary()",
		"func (target *Gadget) MarshalBinary()",
		"func (target *Widget) UnmarshalBinary(",
		// streamable types additionally get a streaming reader
		"WidgetStream",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("generated code is missing %q", want)
		}
	}
	if strings.Contains(got, "GadgetStream") {
		t.Error("Gadget is not streamable and should not get a stream reader")
	}

	// types are emitted in alphabetical order for deterministic output
	if strings.Index(got, "func (target *Gadget) MarshalBinary") > strings.Index(got, "func (target *Widget) MarshalBinary") {
		t.Error("expected Gadget to be generated before Widget")
	}
}

func TestGenerateIsDeterministic(t *testing.T) {
	dir, tc := loadFixture(t)
	out := filepath.Join(dir, "widgets_codecs.go")

	Generate(dir, "widgets", "github.com/opencost/bingen/pkg/util", tc)
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	Generate(dir, "widgets", "github.com/opencost/bingen/pkg/util", tc)
	second, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	if string(first) != string(second) {
		t.Fatal("two generations of the same types produced different output")
	}
}

func TestGenerateUnwritableDirectoryWritesNothing(t *testing.T) {
	_, tc := loadFixture(t)
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	// Generate reports write failures by returning without panicking.
	Generate(missing, "widgets", "github.com/opencost/bingen/pkg/util", tc)

	if _, err := os.Stat(filepath.Join(missing, "widgets_codecs.go")); !os.IsNotExist(err) {
		t.Fatalf("expected no output file, stat err = %v", err)
	}
}

func TestErrorHandlers(t *testing.T) {
	if got := ErrorHandler("err"); got != "return err" {
		t.Fatalf("ErrorHandler = %q", got)
	}
	if got := StreamErrorHandler("err"); got != "stream.err = err\nreturn\n" {
		t.Fatalf("StreamErrorHandler = %q", got)
	}
}

func TestToStreamableTypes(t *testing.T) {
	_, tc := loadFixture(t)

	streamable := toStreamableTypes(tc.Types())
	if len(streamable) != 1 || streamable[0].Name() != "Widget" {
		t.Fatalf("toStreamableTypes = %v, want only Widget", streamable)
	}

	// non-struct types are never streamable
	if got := toStreamableTypes([]types.GenType{types.BasicTypes[0]}); len(got) != 0 {
		t.Fatalf("toStreamableTypes of a basic type = %v, want none", got)
	}
}

func TestGenerateUnformattableSourceWritesNothing(t *testing.T) {
	dir, tc := loadFixture(t)

	// a quote inside the import path produces source that go/format rejects
	Generate(dir, "widgets", `bad"import`, tc)

	if _, err := os.Stat(filepath.Join(dir, "widgets_codecs.go")); !os.IsNotExist(err) {
		t.Fatalf("expected no output file when formatting fails, stat err = %v", err)
	}
}
