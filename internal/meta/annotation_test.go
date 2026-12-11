package meta

import (
	"reflect"
	"testing"
)

func TestParseAnnotation(t *testing.T) {
	tests := []struct {
		name    string
		comment string
		want    *Annotation
		wantOK  bool
	}{
		{
			name:    "no prefix",
			comment: "// just a regular comment",
		},
		{
			name:    "prefix without command separator",
			comment: "// @bingen",
		},
		{
			name:    "generate with target",
			comment: "// @bingen:generate:Widget",
			want:    &Annotation{Command: "generate", Options: map[string]bool{}, Target: "Widget"},
			wantOK:  true,
		},
		{
			name:    "generate with options and target",
			comment: "// @bingen:generate[streamable, stringtable]:Widget",
			want: &Annotation{
				Command: "generate",
				Options: map[string]bool{"streamable": true, "stringtable": true},
				Target:  "Widget",
			},
			wantOK: true,
		},
		{
			name:    "target is trimmed at first space",
			comment: "// @bingen:generate:Widget trailing words",
			want:    &Annotation{Command: "generate", Options: map[string]bool{}, Target: "Widget"},
			wantOK:  true,
		},
		{
			name:    "generate without target",
			comment: "// @bingen:generate",
			want:    &Annotation{Command: "generate", Options: map[string]bool{}},
			wantOK:  true,
		},
		{
			name:    "field annotation does not take a target",
			comment: "//@bingen:field[version=2, default=15]",
			want: &Annotation{
				Command: "field",
				Options: map[string]bool{"version=2": true, "default=15": true},
			},
			wantOK: true,
		},
		{
			name:    "define with nested brackets",
			comment: "// @bingen:define[[]float64]:github.com/x/shared.FloatList",
			want: &Annotation{
				Command: "define",
				Options: map[string]bool{"[]float64": true},
				Target:  "github.com/x/shared.FloatList",
			},
			wantOK: true,
		},
		{
			name:    "unterminated option list is part of the command",
			comment: "// @bingen:set[name=Foo",
			want:    &Annotation{Command: "set[name=Foo", Options: map[string]bool{}},
			wantOK:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ParseAnnotation(tt.comment)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("annotation = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestIsGlobalScopedCommand(t *testing.T) {
	for _, c := range []string{"generate", "import", "set", "end", "define", "GENERATE", "Define"} {
		if !IsGlobalScopedCommand(c) {
			t.Errorf("IsGlobalScopedCommand(%q) = false, want true", c)
		}
	}
	for _, c := range []string{"field", "", "unknown"} {
		if IsGlobalScopedCommand(c) {
			t.Errorf("IsGlobalScopedCommand(%q) = true, want false", c)
		}
	}
}

func TestHasTarget(t *testing.T) {
	for _, c := range []string{"generate", "import", "define", "Import"} {
		if !HasTarget(c) {
			t.Errorf("HasTarget(%q) = false, want true", c)
		}
	}
	for _, c := range []string{"set", "end", "field", ""} {
		if HasTarget(c) {
			t.Errorf("HasTarget(%q) = true, want false", c)
		}
	}
}
