package query

import "strings"

// Constant is a typed value (integer or string) used in expressions and
// predicates. Exactly one of the two types is set. It is a comparable value, so
// it can be used as a map key and compared with ==.
type Constant struct {
	isInt bool
	ival  int
	sval  string
}

// NewIntConstant creates an integer-valued constant.
func NewIntConstant(v int) Constant { return Constant{isInt: true, ival: v} }

// NewStringConstant creates a string-valued constant.
func NewStringConstant(v string) Constant { return Constant{isInt: false, sval: v} }

// IsInt reports whether this constant holds an integer.
func (c Constant) IsInt() bool { return c.isInt }

// AsInt returns the underlying integer value (meaningful only for int constants).
func (c Constant) AsInt() int { return c.ival }

// AsString returns the underlying string value (meaningful only for string constants).
func (c Constant) AsString() string { return c.sval }

// Equals reports whether two constants are equal.
func (c Constant) Equals(other Constant) bool { return c == other }

// CompareTo orders two constants of the same type (<0, 0, >0).
func (c Constant) CompareTo(other Constant) int {
	if c.isInt {
		switch {
		case c.ival < other.ival:
			return -1
		case c.ival > other.ival:
			return 1
		default:
			return 0
		}
	}
	return strings.Compare(c.sval, other.sval)
}

// String returns the textual form of the constant.
func (c Constant) String() string {
	if c.isInt {
		return itoa(c.ival)
	}
	return c.sval
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
