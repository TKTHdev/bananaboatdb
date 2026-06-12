package query

import "github.com/TKTHdev/bananaboatdb/record"

// Expression is one side of a comparison: either a literal constant or a
// reference to a named field of the current row.
type Expression struct {
	val     Constant
	isConst bool
	fldname string
}

// NewConstExpression creates an expression that evaluates to the given constant.
func NewConstExpression(val Constant) *Expression {
	return &Expression{val: val, isConst: true}
}

// NewFieldExpression creates an expression that evaluates to the named field.
func NewFieldExpression(fldname string) *Expression {
	return &Expression{fldname: fldname, isConst: false}
}

// IsFieldName reports whether this expression refers to a field.
func (e *Expression) IsFieldName() bool { return !e.isConst }

// AsConstant returns the underlying constant (valid only when not a field name).
func (e *Expression) AsConstant() Constant { return e.val }

// AsFieldName returns the underlying field name (valid only when a field name).
func (e *Expression) AsFieldName() string { return e.fldname }

// Evaluate resolves this expression against the current row of the scan.
func (e *Expression) Evaluate(s Scan) (Constant, error) {
	if e.isConst {
		return e.val, nil
	}
	return s.GetVal(e.fldname)
}

// AppliesTo reports whether this expression can be evaluated against the schema.
func (e *Expression) AppliesTo(sch *record.Schema) bool {
	if e.isConst {
		return true
	}
	return sch.HasField(e.fldname)
}

// String returns the textual form of the expression.
func (e *Expression) String() string {
	if e.isConst {
		return e.val.String()
	}
	return e.fldname
}
