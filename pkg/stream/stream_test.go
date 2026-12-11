package stream

import "testing"

func TestBingenValueIsNil(t *testing.T) {
	var nilValue *BingenValue
	if !nilValue.IsNil() {
		t.Fatal("expected nil *BingenValue to report IsNil")
	}

	if SingleV(nil).IsNil() {
		t.Fatal("expected non-nil *BingenValue holding a nil Value to not report IsNil")
	}
}

func TestSingleV(t *testing.T) {
	v := SingleV("value")
	if v.Value != "value" {
		t.Fatalf("Value = %v, want %q", v.Value, "value")
	}
	if v.Index != nil {
		t.Fatalf("Index = %v, want nil", v.Index)
	}
}

func TestPairV(t *testing.T) {
	v := PairV("key", 42)
	if v.Index != "key" {
		t.Fatalf("Index = %v, want %q", v.Index, "key")
	}
	if v.Value != 42 {
		t.Fatalf("Value = %v, want 42", v.Value)
	}
}
