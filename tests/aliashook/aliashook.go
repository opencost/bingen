package aliashook

// Hooked is a struct with a preprocess hook that marks the value it encodes.
type Hooked struct {
	Name    string
	Touched bool
}

// HookedAlias is an alias of a struct with a preprocess hook.
type HookedAlias Hooked

// OuterHooked is an alias of an alias of a struct with a preprocess hook.
type OuterHooked HookedAlias

// Holder places the hooked aliases in each position whose original value the
// hook can reach: a field, a pointer, a slice element, and a nested alias.
// (Map values are encoded from a range copy, as for any struct.)
type Holder struct {
	In    HookedAlias
	Ptr   *HookedAlias
	List  []HookedAlias
	Outer OuterHooked
}

func preProcessHooked(h *Hooked) {
	h.Touched = true
}
