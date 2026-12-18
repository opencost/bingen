package nested

// Grid has collections of collections, whose Java element types name List and
// Map without the code that reads or writes them doing so.
type Grid struct {
	Cube  [][][]int
	Index map[string][]map[string]int
	Rows  []map[string][]string
}

// Chained has collections behind more than one alias, which are streamed one
// element at a time. It is declared before them, so it only refers to them.
type Chained struct {
	Tags  MoreTags
	Attrs MoreAttrs
}

type (
	Tags      []string
	MoreTags  Tags
	Attrs     map[string]int
	MoreAttrs Attrs
)
