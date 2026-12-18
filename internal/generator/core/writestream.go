package core

import "github.com/opencost/bingen/internal/types"

// WriteStreamBackend renders a streaming encoder: the inverse of StreamBackend. Instead of reading
// the fields of an existing value, it reads them by name from a source, which provides each slice
// and map field as a length and an iterator. The fields are encoded in wire order, so a caller
// never needs to know it. It reuses the write methods from Backend for everything else, and
// produces the same encoding as EncodeStruct.
//
// For the methods below, source is the expression for a field's slice or map source.
type WriteStreamBackend interface {
	Backend

	// SourceNilGuard renders "if source has no iterator { whenNil } else { whenPresent }".
	SourceNilGuard(e *Emit, source string, whenNil, whenPresent func())

	// WriteSourceLength writes the length declared by the source.
	WriteSourceLength(e *Emit, source string)

	// WriteSliceSource iterates the source, invoking body(elem) to encode each element. It is
	// rendered after SourceNilGuard, not within it, so it must also handle a nil source. The
	// generated code must fail, identifying the field by label, if the number of elements is not
	// the declared length (including when a source can declare one without an iterator), or if
	// the source or the destination reports an error.
	WriteSliceSource(e *Emit, t *types.SliceType, label, source string, body func(elem string))

	// WriteMapSource iterates the source, invoking body(key, value) to encode each entry (key
	// before value). It must fail under the same conditions as WriteSliceSource.
	WriteMapSource(e *Emit, t *types.MapType, label, source string, body func(key, value string))
}

// SourceCollection returns the slice or map type of a field that a write stream source provides
// one element at a time. It returns false for a field that is provided as a single value.
func SourceCollection(t types.GenType) (types.GenType, bool) {
	// resolve first, so that the order types are declared in does not change how a field is provided
	t = types.Resolve(t)

	// a pointer has its own nil flag, which a source cannot represent
	if t.IsPtr() {
		return nil, false
	}
	return streamedCollection(t)
}

// WriteStreamStruct renders the streaming encode body for the provided StructType, encoding each
// of its fields from a source, in order.
func WriteStreamStruct(b WriteStreamBackend, st *types.StructType) (string, []string, error) {
	e := NewEmit(2)
	for _, f := range st.Fields {
		writeStreamField(e, b, st, f)
	}
	return e.Result()
}

func writeStreamField(e *Emit, b WriteStreamBackend, st *types.StructType, f *types.StructField) {
	source := b.EncodeFieldSource(f.Name)

	collection, ok := SourceCollection(f.Type)
	if !ok {
		encodeType(e, b, f.Type, source)
		return
	}

	b.SourceNilGuard(
		e,
		source,
		func() {
			b.WriteNilFlag(e, false)
		},
		func() {
			b.WriteNilFlag(e, true)
			b.WriteSourceLength(e, source)
		})

	label := st.Name() + "." + f.Name

	switch ct := collection.(type) {
	case *types.SliceType:
		b.WriteSliceSource(e, ct, label, source, func(elem string) {
			encodeType(e, b, ct.InnerType, elem)
		})
	case *types.MapType:
		b.WriteMapSource(e, ct, label, source, func(key, value string) {
			encodeType(e, b, ct.KeyType, key)
			encodeType(e, b, ct.ValueType, value)
		})
	}
}
