package query

import "github.com/TKTHdev/bananaboatdb/record"

// Term is a single equality comparison between two expressions.
type Term struct {
	lhs, rhs *Expression
}

// NewTerm creates an equality comparison between two expressions.
func NewTerm(lhs, rhs *Expression) *Term { return &Term{lhs: lhs, rhs: rhs} }

// IsSatisfied reports whether both sides evaluate equal for the current row.
func (t *Term) IsSatisfied(s Scan) (bool, error) {
	lhsval, err := t.lhs.Evaluate(s)
	if err != nil {
		return false, err
	}
	rhsval, err := t.rhs.Evaluate(s)
	if err != nil {
		return false, err
	}
	return rhsval.Equals(lhsval), nil
}

// AppliesTo reports whether this term can be evaluated against the schema.
func (t *Term) AppliesTo(sch *record.Schema) bool {
	return t.lhs.AppliesTo(sch) && t.rhs.AppliesTo(sch)
}

// EquatesWithConstant returns the constant this term equates the field with, and
// true, if the term has the form fldname = <constant>; otherwise false.
func (t *Term) EquatesWithConstant(fldname string) (Constant, bool) {
	if t.lhs.IsFieldName() && t.lhs.AsFieldName() == fldname && !t.rhs.IsFieldName() {
		return t.rhs.AsConstant(), true
	}
	if t.rhs.IsFieldName() && t.rhs.AsFieldName() == fldname && !t.lhs.IsFieldName() {
		return t.lhs.AsConstant(), true
	}
	return Constant{}, false
}

// EquatesWithField returns the other field name, and true, if the term has the
// form fldname = <otherfield>; otherwise false.
func (t *Term) EquatesWithField(fldname string) (string, bool) {
	if t.lhs.IsFieldName() && t.lhs.AsFieldName() == fldname && t.rhs.IsFieldName() {
		return t.rhs.AsFieldName(), true
	}
	if t.rhs.IsFieldName() && t.rhs.AsFieldName() == fldname && t.lhs.IsFieldName() {
		return t.lhs.AsFieldName(), true
	}
	return "", false
}

// String returns the textual form of the term.
func (t *Term) String() string { return t.lhs.String() + "=" + t.rhs.String() }
