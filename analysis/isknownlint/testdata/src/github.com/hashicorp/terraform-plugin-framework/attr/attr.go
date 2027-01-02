// Package attr is a reduced copy of the Plugin Framework package.
package attr

type Value interface {
	Equal(Value) bool
	IsNull() bool
	IsUnknown() bool
}

type String struct{}

func (String) Equal(Value) bool { return false }
func (String) IsNull() bool     { return false }
func (String) IsUnknown() bool  { return false }
