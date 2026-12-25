package aliasdefault

// ForwardHolder has the same fields as Holder, but is declared before the types
// they use. The generator only has a reference to those types when it reads this
// struct, which must not change the defaults.
type ForwardHolder struct {
	Name  string
	Age   Age    //@bingen:field[version=2]
	Score Age    //@bingen:field[version=2, default=5]
	Label Label  //@bingen:field[version=2]
	Note  Label  //@bingen:field[version=2, default=foo]
	Flag  Flag   //@bingen:field[version=2]
	On    Flag   //@bingen:field[version=2, default=true]
	Tags  Tags   //@bingen:field[version=2]
	Attrs Attrs  //@bingen:field[version=2]
	Ptr   IntPtr //@bingen:field[version=2]
}

// Aliases over each kind of underlying type. Versioned fields of these types
// must default to the underlying type's default, converted back to the alias,
// when decoding a payload older than the field.
type (
	Age    int
	Label  string
	Flag   bool
	Tags   []string
	Attrs  map[string]string
	IntPtr *int
)

// LegacyHolder is the version 1 shape of Holder: only Name existed.
type LegacyHolder struct {
	Name string
}

// Holder adds a version 2 field for each alias kind, with and without an
// explicit default.
type Holder struct {
	Name  string
	Age   Age    //@bingen:field[version=2]
	Score Age    //@bingen:field[version=2, default=5]
	Label Label  //@bingen:field[version=2]
	Note  Label  //@bingen:field[version=2, default=foo]
	Flag  Flag   //@bingen:field[version=2]
	On    Flag   //@bingen:field[version=2, default=true]
	Tags  Tags   //@bingen:field[version=2]
	Attrs Attrs  //@bingen:field[version=2]
	Ptr   IntPtr //@bingen:field[version=2]
}
