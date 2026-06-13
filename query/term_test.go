package query

import "testing"

// constScan is a one-row stub Scan exposing a fixed set of field values, enough
// to exercise Term.IsSatisfied without a real table scan.
type constScan struct {
	vals map[string]Constant
}

func (s constScan) BeforeFirst() error                 { return nil }
func (s constScan) Next() (bool, error)                { return false, nil }
func (s constScan) GetVal(f string) (Constant, error)  { return s.vals[f], nil }
func (s constScan) GetInt(f string) (int, error)       { return s.vals[f].AsInt(), nil }
func (s constScan) GetString(f string) (string, error) { return s.vals[f].AsString(), nil }
func (s constScan) HasField(f string) bool             { _, ok := s.vals[f]; return ok }
func (s constScan) Close() error                       { return nil }

func fieldVsConst(op CompOp, c Constant) *Term {
	return NewTermOp(NewFieldExpression("n"), op, NewConstExpression(c))
}

func TestTermIsSatisfiedInt(t *testing.T) {
	row := constScan{vals: map[string]Constant{"n": NewIntConstant(5)}}
	cases := []struct {
		op   CompOp
		rhs  int
		want bool
	}{
		{OpEQ, 5, true}, {OpEQ, 6, false},
		{OpNE, 6, true}, {OpNE, 5, false},
		{OpLT, 6, true}, {OpLT, 5, false},
		{OpLE, 5, true}, {OpLE, 4, false},
		{OpGT, 4, true}, {OpGT, 5, false},
		{OpGE, 5, true}, {OpGE, 6, false},
	}
	for _, c := range cases {
		term := fieldVsConst(c.op, NewIntConstant(c.rhs))
		got, err := term.IsSatisfied(row)
		if err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("n(=5) %s %d = %v, want %v", c.op, c.rhs, got, c.want)
		}
	}
}

func TestTermIsSatisfiedString(t *testing.T) {
	row := constScan{vals: map[string]Constant{"n": NewStringConstant("m")}}
	// String ordering uses Constant.CompareTo (lexicographic).
	if ok, _ := fieldVsConst(OpLT, NewStringConstant("n")).IsSatisfied(row); !ok {
		t.Error(`"m" < "n" should hold`)
	}
	if ok, _ := fieldVsConst(OpGE, NewStringConstant("z")).IsSatisfied(row); ok {
		t.Error(`"m" >= "z" should not hold`)
	}
	if ok, _ := fieldVsConst(OpNE, NewStringConstant("x")).IsSatisfied(row); !ok {
		t.Error(`"m" <> "x" should hold`)
	}
}

func TestTermString(t *testing.T) {
	cases := map[CompOp]string{
		OpEQ: "n=5", OpNE: "n<>5", OpLT: "n<5",
		OpLE: "n<=5", OpGT: "n>5", OpGE: "n>=5",
	}
	for op, want := range cases {
		got := fieldVsConst(op, NewIntConstant(5)).String()
		if got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}

// EquatesWith* feed the planner's statistics; they must only fire for equality.
func TestEquatesWithGuardsNonEquality(t *testing.T) {
	term := fieldVsConst(OpGT, NewIntConstant(5))
	if _, ok := term.EquatesWithConstant("n"); ok {
		t.Error("EquatesWithConstant must be false for a > term")
	}
	eq := fieldVsConst(OpEQ, NewIntConstant(5))
	if c, ok := eq.EquatesWithConstant("n"); !ok || c.AsInt() != 5 {
		t.Errorf("EquatesWithConstant for = term: c=%v ok=%v", c, ok)
	}

	fieldTerm := NewTermOp(NewFieldExpression("a"), OpLT, NewFieldExpression("b"))
	if _, ok := fieldTerm.EquatesWithField("a"); ok {
		t.Error("EquatesWithField must be false for a < term")
	}
}
