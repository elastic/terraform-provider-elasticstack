package bad

import "github.com/hashicorp/terraform-plugin-framework/attr"

type model struct{ Name attr.String }

// custom gets its methods from the embedded framework value.
type custom struct{ attr.String }

func nullFirst(v attr.String) bool {
	return !v.IsNull() && !v.IsUnknown() // want `use typeutils.IsKnown\(v\) instead of !v.IsNull\(\) && !v.IsUnknown\(\)`
}

func unknownFirst(m model) bool {
	return !m.Name.IsUnknown() && !m.Name.IsNull() // want `use typeutils.IsKnown\(m.Name\) instead of !m.Name.IsUnknown\(\) && !m.Name.IsNull\(\)`
}

func interfaceValue(v attr.Value) bool {
	return !v.IsNull() && !v.IsUnknown() // want `typeutils.IsKnown\(v\)`
}

func embedded(v custom, p *custom) bool {
	return !v.IsNull() && !v.IsUnknown() || // want `typeutils.IsKnown\(v\)`
		!p.IsNull() && !p.IsUnknown() // want `typeutils.IsKnown\(p\)`
}

func indexed(attrs map[string]attr.Value) bool {
	return !attrs["a"].IsNull() && !attrs["a"].IsUnknown() // want `typeutils.IsKnown\(attrs\["a"\]\)`
}

func chains(ok bool, a, b attr.String) {
	_ = ok && !a.IsNull() && !a.IsUnknown()                            // want `typeutils.IsKnown\(a\)`
	_ = !a.IsNull() && !a.IsUnknown() && ok                            // want `typeutils.IsKnown\(a\)`
	_ = ok && (!a.IsNull() && !(a.IsUnknown()))                        // want `typeutils.IsKnown\(a\)`
	_ = !a.IsNull() && !a.IsUnknown() && !b.IsUnknown() && !b.IsNull() // want `typeutils.IsKnown\(a\)` `typeutils.IsKnown\(b\)`
	_ = ok && func() bool { return !a.IsNull() && !a.IsUnknown() }()   // want `typeutils.IsKnown\(a\)`
	_ = !a.IsNull() && !a.IsUnknown() && !a.IsNull()                   // want `typeutils.IsKnown\(a\)`
}

func otherReceivers(values []attr.Value, i int, p *attr.String, v any) {
	_ = !values[i+1].IsNull() && !values[i+1].IsUnknown()         // want `typeutils.IsKnown\(values\[i \+ 1\]\)`
	_ = !(*p).IsNull() && !(*p).IsUnknown()                       // want `typeutils.IsKnown\(\*p\)`
	_ = !v.(attr.String).IsNull() && !v.(attr.String).IsUnknown() // want `typeutils.IsKnown\(v.\(attr.String\)\)`
}
