package java

import (
	"fmt"

	"github.com/opencost/bingen/internal/generator/core"
	"github.com/opencost/bingen/internal/types"
)

// sourceFields returns the components of the source record for st, and the imports they require.
func sourceFields(st *types.StructType, runtimePkg string) ([]RecordField, []string) {
	fields := make([]RecordField, 0, len(st.Fields))

	var named []types.GenType
	var runtimeImports []string

	for _, f := range st.Fields {
		typ := JavaType(f.Type)
		collection, _ := core.SourceCollection(f.Type)

		switch ct := collection.(type) {
		case *types.SliceType:
			typ = fmt.Sprintf("SliceSource<%s>", javaType(ct.InnerType, true))
			named = append(named, ct.InnerType)
			runtimeImports = append(runtimeImports, runtimePkg+".SliceSource")
		case *types.MapType:
			typ = fmt.Sprintf("MapSource<%s, %s>", javaType(ct.KeyType, true), javaType(ct.ValueType, true))
			named = append(named, ct.KeyType, ct.ValueType)
			runtimeImports = append(runtimeImports, runtimePkg+".MapSource")
		default:
			named = append(named, f.Type)
		}

		fields = append(fields, RecordField{Name: JavaFieldName(f.Name), Type: typ})
	}

	return fields, requiredImports(named, runtimeImports...)
}

// javaWriteStreamBackend renders the Java encoding statements for a write stream. It differs from
// JavaBackend in that fields are read from a source, rather than from an instance of the type.
type javaWriteStreamBackend struct {
	*JavaBackend
}

// NewJavaWriteStreamBackend creates the backend used to render Java write streams.
func NewJavaWriteStreamBackend(runtimePkg string) core.WriteStreamBackend {
	return &javaWriteStreamBackend{JavaBackend: NewJavaBackend(runtimePkg)}
}

func (j *javaWriteStreamBackend) EncodeFieldSource(field string) string {
	return fmt.Sprintf("source.%s()", JavaFieldName(field))
}

// SourceNilGuard checks the source itself, as a source that is not null always has elements to iterate.
func (j *javaWriteStreamBackend) SourceNilGuard(e *core.Emit, source string, whenNil, whenPresent func()) {
	j.NilGuard(e, source, whenNil, whenPresent)
}

func (j *javaWriteStreamBackend) WriteSourceLength(e *core.Emit, source string) {
	e.Linef("buff.writeInt(%s.length()); // source length", source)
}

func (j *javaWriteStreamBackend) WriteSliceSource(e *core.Emit, t *types.SliceType, label, source string, body func(elem string)) {
	elem := e.NextVar()

	j.forEach(e, label, source, elem, func() {
		body(elem)
	})
}

func (j *javaWriteStreamBackend) WriteMapSource(e *core.Emit, t *types.MapType, label, source string, body func(key, value string)) {
	k := e.NextVar()
	v := e.NextVar()

	j.forEach(e, label, source, fmt.Sprintf("(%s, %s)", k, v), func() {
		body(k, v)
	})
}

// forEach renders the iteration of a source, which is null for a nil collection. The runtime source
// types validate the length. Exceptions from the source or the destination are not caught.
func (j *javaWriteStreamBackend) forEach(e *core.Emit, label, source, params string, body func()) {
	e.Linef("if (%s != null) {", source)
	e.Indented(func() {
		e.Linef("%s.forEach(%q, %s -> {", source, label, params)
		e.Indented(body)
		e.Line("});")
	})
	e.Line("}")
}
