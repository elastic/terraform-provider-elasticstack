package good

import "github.com/hashicorp/terraform-plugin-framework/attr"

type model struct{ Name, Other attr.String }

// flag is not a framework value although it has both methods.
type flag struct{}

func (flag) IsNull() bool    { return false }
func (flag) IsUnknown() bool { return false }

// lookalike has an Equal method that does not take an attr.Value.
type lookalike struct{ flag }

func (lookalike) Equal(lookalike) bool { return false }

func IsKnown(v attr.Value) bool { return v != nil }

func load() attr.String { return attr.String{} }

func helper(v attr.String) bool { return IsKnown(v) }

func singleChecks(ok bool, v attr.String) {
	_ = !v.IsNull()
	_ = !v.IsUnknown() && ok
	_ = !v.IsNull() && !v.IsNull()
	_ = !v.IsNull() && v.IsUnknown()
	_ = v.IsNull() || v.IsUnknown()
	_ = !v.IsNull() || !v.IsUnknown()
}

func differentValues(m model) bool {
	return !m.Name.IsNull() && !m.Other.IsUnknown()
}

func otherTypes(f flag, l lookalike) bool {
	return !f.IsNull() && !f.IsUnknown() && !l.IsNull() && !l.IsUnknown()
}

func documentedLimits(ok bool, v attr.String) {
	_ = !(v.IsNull() || v.IsUnknown())
	_ = !v.IsNull() && ok && !v.IsUnknown()
	_ = !load().IsNull() && !load().IsUnknown()
}

// Every receive takes another value from the channel.
func receives(ch chan attr.String) bool {
	return !(<-ch).IsNull() && !(<-ch).IsUnknown()
}

// The literals differ, although a shortened form of them looks the same.
func literals(a, b attr.Value) bool {
	return ![]attr.Value{a}[0].IsNull() && ![]attr.Value{b}[0].IsUnknown()
}

func assertedTypes(v any) bool {
	return !v.(interface {
		attr.Value
		A()
	}).IsNull() && !v.(interface {
		attr.Value
		B()
	}).IsUnknown()
}
