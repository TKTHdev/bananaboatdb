package query

import "strings"

// Predicate is a boolean condition expressed as the conjunction (AND) of zero or
// more terms. An empty predicate is always satisfied.
type Predicate struct {
	terms []*Term
}

// NewPredicate creates an empty predicate satisfied by every row.
func NewPredicate() *Predicate { return &Predicate{} }

// NewPredicateFromTerm creates a predicate consisting of a single term.
func NewPredicateFromTerm(t *Term) *Predicate { return &Predicate{terms: []*Term{t}} }

// ConjoinWith appends the given predicate's terms onto this one (logical AND).
func (p *Predicate) ConjoinWith(pred *Predicate) {
	p.terms = append(p.terms, pred.terms...)
}

// IsSatisfied reports whether every term holds for the current row of the scan.
func (p *Predicate) IsSatisfied(s Scan) (bool, error) {
	for _, t := range p.terms {
		ok, err := t.IsSatisfied(s)
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

// EquatesWithConstant returns the constant some term equates the field with, and
// true, if such a term exists; otherwise false.
func (p *Predicate) EquatesWithConstant(fldname string) (Constant, bool) {
	for _, t := range p.terms {
		if c, ok := t.EquatesWithConstant(fldname); ok {
			return c, true
		}
	}
	return Constant{}, false
}

// EquatesWithField returns the joined field name, and true, if some term equates
// the field with another field; otherwise false.
func (p *Predicate) EquatesWithField(fldname string) (string, bool) {
	for _, t := range p.terms {
		if f, ok := t.EquatesWithField(fldname); ok {
			return f, true
		}
	}
	return "", false
}

// IsEmpty reports whether the predicate has no terms.
func (p *Predicate) IsEmpty() bool { return len(p.terms) == 0 }

// String returns the textual form of the predicate.
func (p *Predicate) String() string {
	parts := make([]string, len(p.terms))
	for i, t := range p.terms {
		parts[i] = t.String()
	}
	return strings.Join(parts, " and ")
}
