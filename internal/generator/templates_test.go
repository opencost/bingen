package generator

import (
	"reflect"
	"strings"
	"testing"

	"github.com/opencost/bingen/internal/generator/vars"
	"github.com/opencost/bingen/internal/types"
)

func TestMakeMap(t *testing.T) {
	got := MakeMap("A", 1, "B", "two")
	want := map[string]any{"A": 1, "B": "two"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MakeMap = %v, want %v", got, want)
	}

	// a non-string key is skipped along with its value
	got = MakeMap(42, "ignored", "Kept", true)
	want = map[string]any{"Kept": true}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MakeMap with a bad key = %v, want %v", got, want)
	}

	if got := MakeMap(); len(got) != 0 {
		t.Fatalf("MakeMap() = %v, want empty", got)
	}
}

func TestToDefaultValue(t *testing.T) {
	tests := []struct {
		name  string
		code  uint8
		value string
		want  string
	}{
		{"string", types.TypeString, "hello", `"hello"`},
		{"empty string", types.TypeString, "", `""`},
		{"bool empty", types.TypeBool, "", "false"},
		{"bool value", types.TypeBool, "true", "true"},
		{"int empty", types.TypeInt, "", "int(0)"},
		{"int value", types.TypeInt, "15", "int(15)"},
		{"int8 value", types.TypeInt8, "-3", "int8(-3)"},
		{"uint64 value", types.TypeUInt64, "9", "uint64(9)"},
		{"float32 empty", types.TypeFloat32, "", "float32(0)"},
		{"float64 value", types.TypeFloat64, "1.5", "float64(1.5)"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ToDefaultValue(tt.code, tt.value); got != tt.want {
				t.Fatalf("ToDefaultValue = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParamHelpers(t *testing.T) {
	ctx := NewGeneratorContextFactory(ErrorHandler).NewContext(nil)
	typ := types.BasicTypes[0]
	target := vars.AsTarget("x")

	w := ToWriteParams(ctx, typ, target)
	if w.Context != ctx || w.Type != typ || w.Target != target {
		t.Fatalf("ToWriteParams = %+v", w)
	}

	r := ToReadParams(ctx, typ, target, true)
	if r.Context != ctx || r.Type != typ || r.Target != target || !r.Set {
		t.Fatalf("ToReadParams = %+v", r)
	}

	s := ToStreamParams(ctx, typ)
	if s.Context != ctx || s.Type != typ {
		t.Fatalf("ToStreamParams = %+v", s)
	}
}

func TestWriteSupportTemplate(t *testing.T) {
	var out strings.Builder
	err := WriteSupportTemplate(&out, SupportParams{
		Package:      "widgets",
		Imports:      []string{"time"},
		BufferImport: "github.com/opencost/bingen/pkg/util",
	})
	if err != nil {
		t.Fatalf("WriteSupportTemplate: %v", err)
	}

	got := out.String()
	for _, want := range []string{"package widgets", `"time"`, "github.com/opencost/bingen/pkg/util"} {
		if !strings.Contains(got, want) {
			t.Errorf("support template output is missing %q", want)
		}
	}
}
