package query

import "github.com/TKTHdev/bananaboatdb/record"

// CompOp is the comparison operator joining the two sides of a Term.
type CompOp int

const (
	OpEQ CompOp = iota // =
	OpNE               // <>, !=
	OpLT               // <
	OpLE               // <=
	OpGT               // >
	OpGE               // >=
)

// String returns the SQL text of the operator.
func (op CompOp) String() string {
	switch op {
	case OpNE:
		return "<>"
	case OpLT:
		return "<"
	case OpLE:
		return "<="
	case OpGT:
		return ">"
	case OpGE:
		return ">="
	default:
		return "="
	}
}

// ParseCompOp maps an operator's SQL text to a CompOp. The accepted forms are
// =, <>, !=, <, <=, >, >=.
func ParseCompOp(s string) (CompOp, bool) {
	switch s {
	case "=":
		return OpEQ, true
	case "<>", "!=":
		return OpNE, true
	case "<":
		return OpLT, true
	case "<=":
		return OpLE, true
	case ">":
		return OpGT, true
	case ">=":
		return OpGE, true
	default:
		return OpEQ, false
	}
}

// Term is a single comparison between two expressions.
type Term struct {
	lhs, rhs *Expression
	op       CompOp
}

// NewTerm creates an equality comparison between two expressions.
func NewTerm(lhs, rhs *Expression) *Term { return &Term{lhs: lhs, rhs: rhs, op: OpEQ} }

// NewTermOp creates a comparison between two expressions using the given operator.
func NewTermOp(lhs *Expression, op CompOp, rhs *Expression) *Term {
	return &Term{lhs: lhs, rhs: rhs, op: op}
}

// IsSatisfied reports whether the comparison holds for the current row. Equality
// and inequality use type-safe value equality; the ordering operators rely on
// Constant.CompareTo (ordering across mismatched types is left undefined, as in
// SimpleDB's loose typing).
func (t *Term) IsSatisfied(s Scan) (bool, error) {
	lhsval, err := t.lhs.Evaluate(s)
	if err != nil {
		return false, err
	}
	rhsval, err := t.rhs.Evaluate(s)
	if err != nil {
		return false, err
	}
	switch t.op {
	case OpEQ:
		return lhsval.Equals(rhsval), nil
	case OpNE:
		return !lhsval.Equals(rhsval), nil
	case OpLT:
		return lhsval.CompareTo(rhsval) < 0, nil
	case OpLE:
		return lhsval.CompareTo(rhsval) <= 0, nil
	case OpGT:
		return lhsval.CompareTo(rhsval) > 0, nil
	case OpGE:
		return lhsval.CompareTo(rhsval) >= 0, nil
	default:
		return false, nil
	}
}

// AppliesTo reports whether this term can be evaluated against the schema.
func (t *Term) AppliesTo(sch *record.Schema) bool {
	return t.lhs.AppliesTo(sch) && t.rhs.AppliesTo(sch)
}

// EquatesWithConstant returns the constant this term equates the field with, and
// true, if the term has the form fldname = <constant>; otherwise false.
func (t *Term) EquatesWithConstant(fldname string) (Constant, bool) {
	if t.op != OpEQ {
		return Constant{}, false
	}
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
	if t.op != OpEQ {
		return "", false
	}
	if t.lhs.IsFieldName() && t.lhs.AsFieldName() == fldname && t.rhs.IsFieldName() {
		return t.rhs.AsFieldName(), true
	}
	if t.rhs.IsFieldName() && t.rhs.AsFieldName() == fldname && t.lhs.IsFieldName() {
		return t.lhs.AsFieldName(), true
	}
	return "", false
}

// String returns the textual form of the term.
func (t *Term) String() string { return t.lhs.String() + t.op.String() + t.rhs.String() }
