package golang

import "testing"

func TestAddressOf(t *testing.T) {
	cases := []struct {
		expr string
		want string
	}{
		// addressable values take a plain address
		{"target.In", "&target.In"},
		{"target.List[v2]", "&target.List[v2]"},
		{"v8", "&v8"},
		// a dereference folds back to its pointer instead of &*p (SA4001)
		{"*target.Ptr", "target.Ptr"},
		{"(*v0)", "v0"},
		{"(*(*HookedAlias)(&target.Outer))", "(*HookedAlias)(&target.Outer)"},
		// a dereference that is not the whole expression must not be folded
		{"(*a).b", "&(*a).b"},
		{"(*a)[i]", "&(*a)[i]"},
	}

	for _, tc := range cases {
		if got := addressOf(tc.expr); got != tc.want {
			t.Errorf("addressOf(%q) = %q, want %q", tc.expr, got, tc.want)
		}
	}
}
