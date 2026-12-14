package aliasstruct

// Inner is a generated struct whose MarshalBinaryWithContext has a pointer
// receiver, so it can only be called on an addressable value.
type Inner struct {
	Name  string
	Count int
}

// InnerAlias is an alias of a struct: encoding converts it to Inner, and the
// converted value is not addressable.
type InnerAlias Inner

// OuterAlias is an alias of an alias of a struct.
type OuterAlias InnerAlias

// Holder places the struct aliases in each position a value can be encoded
// from: a field, a pointer, a slice element, a map value, and a nested alias.
type Holder struct {
	In    InnerAlias
	Ptr   *InnerAlias
	List  []InnerAlias
	ByKey map[string]InnerAlias
	Outer OuterAlias
}
