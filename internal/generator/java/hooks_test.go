package java

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/opencost/bingen/internal/types"
)

// noteHooksSource replaces the generated no-op NoteHooks in the test output, so
// the points at which the generated codecs call each hook are observable.
const noteHooksSource = `package com.opencost.note;

public interface NoteHooks {
    // preProcess derives Length from Text before encoding.
    default Note preProcess(Note n) {
        return new Note(n.text(), n.text().length());
    }

    // postProcess upper-cases Text after decoding.
    default Note postProcess(Note n) {
        return new Note(n.text().toUpperCase(), n.length());
    }
}
`

// noteMainSource round-trips Note("abc", 0) and prints the decoded record.
const noteMainSource = `import com.opencost.note.Note;
import com.opencost.note.NoteEncoder;
import com.opencost.note.NoteDecoder;

public final class NoteMain {
    public static void main(String[] args) {
        Note out = NoteDecoder.fromBytes(NoteEncoder.toBytes(new Note("abc", 0)));
        System.out.print(out.text() + " " + out.length());
    }
}
`

// hookStruct builds a two field struct with the given hooks enabled.
func hookStruct(name string, pre, post, migrate bool) *types.StructType {
	return &types.StructType{
		BasicType: types.NewBasicType("", name, types.TypeStruct, false, false),
		Fields: []*types.StructField{
			{Name: "Text", Type: types.BasicTypes[types.TypeString]},
			{Name: "Length", Type: types.BasicTypes[types.TypeInt]},
		},
		Opts: &types.GenerateTypeOpts{
			SetName:       "Note",
			SetVersion:    1,
			IsPreProcess:  pre,
			IsPostProcess: post,
			IsMigration:   migrate,
		},
	}
}

// TestHooks_PreAndPostProcess verifies that the generated hooks interface is a
// no-op by default, and that the encoder and decoder call the pre-process and
// post-process hooks around the wire.
func TestHooks_PreAndPostProcess(t *testing.T) {
	const goPackage = "note"
	const harnessName = "NoteMain"

	checkJava(t)

	cases := []struct {
		name  string
		hooks []*javaSource
		want  string
	}{
		{"generated no-op", nil, "abc 0"},
		{"hook points fire", []*javaSource{{
			FileName: filepath.Join("com", "opencost", "note", "NoteHooks.java"),
			Source:   noteHooksSource,
		}}, "ABC 3"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := buildJavaTestFromTypes(t, ".", goPackage, BaseJavaPackage,
				newTypesCollectionWith(hookStruct("Note", true, true, false)),
				&javaSource{FileName: harnessName, Source: noteMainSource},
				tc.hooks...,
			)

			o, err := runJavaTest(t, out, harnessName)
			if err != nil {
				t.Fatalf("%s failed: %v\n%s", harnessName, err, o)
			}
			if string(o) != tc.want {
				t.Fatalf("decoded = %q, want %q", o, tc.want)
			}
		})
	}
}

// TestHooks_InterfaceMatchesOptions verifies that each type gets exactly the
// hook methods its annotation enables, that a type with none gets no hooks
// interface, and that every combination compiles with its codecs.
func TestHooks_InterfaceMatchesOptions(t *testing.T) {
	checkJava(t)

	const (
		pre     = "default %s preProcess(%s value)"
		post    = "default %s postProcess(%s value)"
		migrate = "default %s migrate(%s value, int fromVersion, int toVersion)"
	)

	cases := []struct {
		typeName string
		methods  []string
	}{
		{"Plain", nil},
		{"Pre", []string{pre}},
		{"Post", []string{post}},
		{"Migrate", []string{migrate}},
		{"All", []string{pre, post, migrate}},
	}

	var structs []types.GenType
	for _, tc := range cases {
		has := func(m string) bool {
			for _, method := range tc.methods {
				if method == m {
					return true
				}
			}
			return false
		}
		structs = append(structs, hookStruct(tc.typeName, has(pre), has(post), has(migrate)))
	}

	out := buildJavaTestFromTypes(t, ".", "hooked", BaseJavaPackage, newTypesCollectionWith(structs...),
		&javaSource{FileName: "Unused", Source: "final class Unused {}\n"})

	for _, tc := range cases {
		t.Run(tc.typeName, func(t *testing.T) {
			path := filepath.Join(out, "com", "opencost", "hooked", tc.typeName+"Hooks.java")
			data, err := os.ReadFile(path)
			if len(tc.methods) == 0 {
				if !os.IsNotExist(err) {
					t.Fatalf("want no %s, got err = %v", path, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("reading hooks interface: %v", err)
			}

			src := string(data)
			if got := strings.Count(src, "    default "); got != len(tc.methods) {
				t.Errorf("got %d hook methods, want %d:\n%s", got, len(tc.methods), src)
			}
			for _, method := range tc.methods {
				if want := strings.ReplaceAll(method, "%s", tc.typeName); !strings.Contains(src, want) {
					t.Errorf("missing %q in:\n%s", want, src)
				}
			}
		})
	}
}

// TestHooks_OpencostCompiles compiles the whole generated opencost tree and
// round-trips an AssetSet, whose go hooks have no handwritten Java counterpart.
func TestHooks_OpencostCompiles(t *testing.T) {
	const harnessName = "AssetSetMain"
	const source = `import com.opencost.opencost.AssetSet;
import com.opencost.opencost.AssetSetDecoder;
import com.opencost.opencost.AssetSetEncoder;
import com.opencost.opencost.Window;
import java.util.List;

public final class AssetSetMain {
    public static void main(String[] args) {
        AssetSet in = AssetSet.builder()
            .fromSource("src")
            .warnings(List.of("w"))
            .window(Window.builder().build())
            .build();
        AssetSet out = AssetSetDecoder.fromBytes(AssetSetEncoder.toBytes(in));
        System.out.print(in.equals(out));
    }
}
`

	checkJava(t)

	out := buildJavaTest(t, "opencost", &javaSource{FileName: harnessName, Source: source})
	o, err := runJavaTest(t, out, harnessName)
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", harnessName, err, o)
	}
	if string(o) != "true" {
		t.Fatalf("AssetSet did not round-trip: %s", o)
	}
}
