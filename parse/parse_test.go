package parse

import (
	"errors"
	"testing"

	"github.com/TKTHdev/bananaboatdb/record"
)

func TestParseQuery(t *testing.T) {
	p := NewParser("select a, b from t1, t2 where a = 5 and b = 'hi'")
	qd, err := p.Query()
	if err != nil {
		t.Fatal(err)
	}
	if got := qd.Fields(); len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Errorf("fields = %v", got)
	}
	if got := qd.Tables(); len(got) != 2 || got[0] != "t1" || got[1] != "t2" {
		t.Errorf("tables = %v", got)
	}
	c, ok := qd.Pred().EquatesWithConstant("a")
	if !ok || !c.IsInt() || c.AsInt() != 5 {
		t.Errorf("predicate a=5 not parsed: %v %v", c, ok)
	}
	c2, ok := qd.Pred().EquatesWithConstant("b")
	if !ok || c2.AsString() != "hi" {
		t.Errorf("predicate b='hi' not parsed: %v %v", c2, ok)
	}
}

func TestParseInsert(t *testing.T) {
	p := NewParser("insert into mytbl (a, b) values (42, 'x')")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := cmd.(*InsertData)
	if !ok {
		t.Fatalf("expected *InsertData, got %T", cmd)
	}
	if d.TableName() != "mytbl" {
		t.Errorf("table = %q", d.TableName())
	}
	if len(d.Fields()) != 2 || d.Fields()[0] != "a" || d.Fields()[1] != "b" {
		t.Errorf("fields = %v", d.Fields())
	}
	vals := d.Vals()
	if len(vals) != 2 || !vals[0].IsInt() || vals[0].AsInt() != 42 || vals[1].AsString() != "x" {
		t.Errorf("vals = %v", vals)
	}
}

func TestParseDelete(t *testing.T) {
	p := NewParser("delete from t where a = 1")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := cmd.(*DeleteData)
	if !ok {
		t.Fatalf("expected *DeleteData, got %T", cmd)
	}
	if d.TableName() != "t" {
		t.Errorf("table = %q", d.TableName())
	}
	if _, ok := d.Pred().EquatesWithConstant("a"); !ok {
		t.Error("predicate a=1 not parsed")
	}
}

func TestParseUpdate(t *testing.T) {
	p := NewParser("update t set a = 9 where b = 'z'")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := cmd.(*ModifyData)
	if !ok {
		t.Fatalf("expected *ModifyData, got %T", cmd)
	}
	if d.TableName() != "t" || d.TargetField() != "a" {
		t.Errorf("table=%q field=%q", d.TableName(), d.TargetField())
	}
}

func TestParseCreateTable(t *testing.T) {
	p := NewParser("create table t (a int, b varchar(20))")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	d, ok := cmd.(*CreateTableData)
	if !ok {
		t.Fatalf("expected *CreateTableData, got %T", cmd)
	}
	sch := d.NewSchema()
	if sch.Type("a") != record.Integer {
		t.Errorf("a should be int")
	}
	if sch.Type("b") != record.Varchar || sch.Length("b") != 20 {
		t.Errorf("b should be varchar(20), got type=%d len=%d", sch.Type("b"), sch.Length("b"))
	}
}

func TestParseCreateViewAndIndex(t *testing.T) {
	p := NewParser("create view v as select a from t where a = 1")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	vd, ok := cmd.(*CreateViewData)
	if !ok {
		t.Fatalf("expected *CreateViewData, got %T", cmd)
	}
	if vd.ViewName() != "v" {
		t.Errorf("view name = %q", vd.ViewName())
	}
	if vd.ViewDef() != "select a from t where a=1" {
		t.Errorf("view def = %q", vd.ViewDef())
	}

	p2 := NewParser("create index idx on t (a)")
	cmd2, err := p2.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	id, ok := cmd2.(*CreateIndexData)
	if !ok {
		t.Fatalf("expected *CreateIndexData, got %T", cmd2)
	}
	if id.IndexName() != "idx" || id.TableName() != "t" || id.FieldName() != "a" {
		t.Errorf("index data = %+v", id)
	}
}

func TestParseComparisonOperators(t *testing.T) {
	// Every comparison operator should parse and round-trip through String().
	cases := map[string]string{
		"select a from t where a = 5":  "select a from t where a=5",
		"select a from t where a <> 5": "select a from t where a<>5",
		"select a from t where a != 5": "select a from t where a<>5", // != normalizes to <>
		"select a from t where a < 5":  "select a from t where a<5",
		"select a from t where a <= 5": "select a from t where a<=5",
		"select a from t where a > 5":  "select a from t where a>5",
		"select a from t where a >= 5": "select a from t where a>=5",
	}
	for in, want := range cases {
		qd, err := NewParser(in).Query()
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got := qd.String(); got != want {
			t.Errorf("%q round-tripped to %q, want %q", in, got, want)
		}
	}
}

func TestParseViewWithComparison(t *testing.T) {
	// A view's definition is reconstructed via QueryData.String(); the operator
	// must survive serialization.
	p := NewParser("create view v as select a from t where a > 5")
	cmd, err := p.UpdateCmd()
	if err != nil {
		t.Fatal(err)
	}
	vd := cmd.(*CreateViewData)
	if vd.ViewDef() != "select a from t where a>5" {
		t.Errorf("view def = %q", vd.ViewDef())
	}
}

func TestParseLoneBangIsError(t *testing.T) {
	p := NewParser("select a from t where a ! 5")
	if _, err := p.Query(); !errors.Is(err, ErrBadSyntax) {
		t.Errorf("expected ErrBadSyntax for lone '!', got %v", err)
	}
}

func TestParseBadSyntax(t *testing.T) {
	p := NewParser("select from") // missing field list
	if _, err := p.Query(); !errors.Is(err, ErrBadSyntax) {
		t.Errorf("expected ErrBadSyntax, got %v", err)
	}
}
