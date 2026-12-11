package vars

import (
	"reflect"
	"testing"
)

func TestTargetHelpers(t *testing.T) {
	target := AsTarget("x")

	if got := target.String(); got != "x" {
		t.Fatalf("String = %q, want x", got)
	}
	if got := target.Deref(); got != "*x" {
		t.Fatalf("Deref = %q, want *x", got)
	}
	if got := target.Ref(); got != "&x" {
		t.Fatalf("Ref = %q, want &x", got)
	}
	if got := target.CastAs("int"); got != "int(x)" {
		t.Fatalf("CastAs = %q, want int(x)", got)
	}
}

func TestTargetConstructors(t *testing.T) {
	if got := NewFieldTarget("obj", "Field"); got != "obj.Field" {
		t.Fatalf("NewFieldTarget = %q", got)
	}
	if got := NewIndexedTarget("items", "i"); got != "items[i]" {
		t.Fatalf("NewIndexedTarget = %q", got)
	}
	if got := NewCastedTarget("uint8", "v"); got != "uint8(v)" {
		t.Fatalf("NewCastedTarget = %q", got)
	}
	if got := NewTypeCastedTarget("*int", "v"); got != "((*int)(v))" {
		t.Fatalf("NewTypeCastedTarget = %q", got)
	}
}

func TestAlphaCharFor(t *testing.T) {
	tests := []struct {
		in   rune
		want string
	}{
		{A, "a"},
		{M, "m"},
		{Z, "z"},
		{A - 1, ""},
		{Z + 1, ""},
		{'0', ""},
	}
	for _, tt := range tests {
		if got := AlphaCharFor(tt.in); got != tt.want {
			t.Errorf("AlphaCharFor(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestToAlphaChars(t *testing.T) {
	got := ToAlphaChars(A, '!', C, Z+1, Z)
	if want := []string{"a", "c", "z"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ToAlphaChars = %v, want %v", got, want)
	}
	if got := ToAlphaChars(); len(got) != 0 {
		t.Fatalf("ToAlphaChars() = %v, want empty", got)
	}
}

func TestAllAlphaRunes(t *testing.T) {
	all := AllAlphaRunes()
	if len(all) != 26 || all[0] != A || all[25] != Z {
		t.Fatalf("AllAlphaRunes = %v, want a..z", string(all))
	}
}

func TestSkipAllBut(t *testing.T) {
	skip := SkipAllBut(I, J)
	if len(skip) != 24 {
		t.Fatalf("skipped %d runes, want 24", len(skip))
	}
	for _, r := range skip {
		if r == I || r == J {
			t.Fatalf("%q should not be skipped", r)
		}
	}
	if got := SkipAllBut(AllAlphaRunes()...); len(got) != 0 {
		t.Fatalf("allowing everything should skip nothing, got %v", got)
	}
}

func TestAlphaVarNamesCycle(t *testing.T) {
	names := NewAlphaVarNames()

	for i, want := range []string{"a", "b", "c"} {
		if got := names.Next(); got != want {
			t.Fatalf("name %d = %q, want %q", i, got, want)
		}
	}

	// after 26 names, the cycle repeats each letter once more
	for i := 3; i < 26; i++ {
		names.Next()
	}
	if got := names.Next(); got != "aa" {
		t.Fatalf("27th name = %q, want aa", got)
	}
}

func TestAlphaVarNamesSkip(t *testing.T) {
	names := NewAlphaVarNames(A, B)
	if got := names.Next(); got != "c" {
		t.Fatalf("first name = %q, want c (a and b skipped)", got)
	}

	only := NewAlphaVarNames(SkipAllBut(I, J)...)
	for _, want := range []string{"i", "j", "ii", "jj", "iii"} {
		if got := only.Next(); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
}
