package golang

import (
	"fmt"
	"go/token"
	"unicode"
	"unicode/utf8"

	"github.com/opencost/bingen/internal/generator/core"
	"github.com/opencost/bingen/internal/types"
)

// SourceField is a field of the generated source type for a write stream.
type SourceField struct {
	Name string
	Type string
}

// sourceFields returns the fields of the source type for st. Sources are populated from outside of
// the package, so every field is exported. It returns an error if that isn't possible, or if two
// fields would then share a name.
func sourceFields(st *types.StructType) ([]SourceField, error) {
	fields := make([]SourceField, 0, len(st.Fields))
	origins := make(map[string]string, len(st.Fields))

	for _, f := range st.Fields {
		name := exportedName(f.Name)
		if !token.IsExported(name) {
			return nil, fmt.Errorf("streamable type %s: field %q has no exported form", st.Name(), f.Name)
		}
		if origin, ok := origins[name]; ok {
			return nil, fmt.Errorf("streamable type %s: fields %q and %q are both exported as %q", st.Name(), origin, f.Name, name)
		}
		origins[name] = f.Name

		fields = append(fields, SourceField{Name: name, Type: sourceTypeName(f.Type)})
	}

	return fields, nil
}

// sourceTypeName returns the type that a source provides a field of type t as.
func sourceTypeName(t types.GenType) string {
	collection, _ := core.SourceCollection(t)

	switch ct := collection.(type) {
	case *types.SliceType:
		return fmt.Sprintf("bstream.SliceSource[%s]", ct.InnerType.TypeName())
	case *types.MapType:
		return fmt.Sprintf("bstream.MapSource[%s, %s]", ct.KeyType.TypeName(), ct.ValueType.TypeName())
	default:
		return t.TypeName()
	}
}

func exportedName(field string) string {
	r, size := utf8.DecodeRuneInString(field)
	return string(unicode.ToUpper(r)) + field[size:]
}

// goWriteStreamBackend renders the Go encoding statements for a write stream. It differs from
// GoBackend in that fields are read from a source, rather than from an instance of the type.
type goWriteStreamBackend struct {
	*GoBackend
}

// NewGoWriteStreamBackend creates the backend used to render Go write streams.
func NewGoWriteStreamBackend() core.WriteStreamBackend {
	return &goWriteStreamBackend{GoBackend: NewGoBackend()}
}

func (g *goWriteStreamBackend) EncodeFieldSource(field string) string {
	return "source." + exportedName(field)
}

func (g *goWriteStreamBackend) SourceNilGuard(e *core.Emit, source string, whenNil, whenPresent func()) {
	g.NilGuard(e, source+".All", whenNil, whenPresent)
}

func (g *goWriteStreamBackend) WriteSourceLength(e *core.Emit, source string) {
	e.Linef("buff.WriteInt(%s.Len) // source length", source)
}

func (g *goWriteStreamBackend) WriteSliceSource(e *core.Emit, t *types.SliceType, label, source string, body func(elem string)) {
	elem := e.NextVar()

	ds := core.BeginDebugScope(g, e, "write", "streaming-slice", t.Name())
	defer ds.End()

	g.forEach(e, label, source, fmt.Sprintf("%s %s", elem, t.InnerType.TypeName()), func() {
		body(elem)
	})
}

func (g *goWriteStreamBackend) WriteMapSource(e *core.Emit, t *types.MapType, label, source string, body func(key, value string)) {
	k := e.NextVar()
	v := e.NextVar()

	ds := core.BeginDebugScope(g, e, "write", "streaming-map", t.Name())
	defer ds.End()

	g.forEach(e, label, source, fmt.Sprintf("%s %s, %s %s", k, t.KeyType.TypeName(), v, t.ValueType.TypeName()), func() {
		body(k, v)
	})
}

// forEach renders the iteration of a source. The bstream source types validate the length and
// report the source's error. Checking the buffer after each element stops the source as soon as
// the io.Writer fails, rather than reading the rest of it for nothing.
func (g *goWriteStreamBackend) forEach(e *core.Emit, label, source, params string, body func()) {
	err := e.NextVar()

	e.Linef("%s := %s.ForEach(func(%s) error {", err, source, params)
	e.Indented(func() {
		body()
		e.Line("return buff.Err()")
	})
	e.Line("})")
	e.Linef("if %s != nil {", err)
	e.Indented(func() {
		e.Linef(`return fmt.Errorf("streaming %s: %%w", %s)`, label, err)
	})
	e.Line("}")
}
