package query

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

func newTx(t *testing.T) *tx.Transaction {
	t.Helper()
	fm, err := file.NewFileMgr(t.TempDir(), 400)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fm.Close() })
	lm, err := log.NewLogMgr(fm, "simpledb.log")
	if err != nil {
		t.Fatal(err)
	}
	bm := buffer.NewBufferMgr(fm, lm, 8)
	tr, err := tx.NewTransaction(fm, lm, bm)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func abSchema() *record.Schema {
	sch := record.NewSchema()
	sch.AddIntField("A")
	sch.AddStringField("B", 9)
	return sch
}

func TestTableScanInsertDeleteScan(t *testing.T) {
	tr := newTx(t)
	layout := record.NewLayout(abSchema())
	ts, err := NewTableScan(tr, "tabletest", layout)
	if err != nil {
		t.Fatal(err)
	}

	// Insert 50 records with A = i.
	if err := ts.BeforeFirst(); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 50; i++ {
		if err := ts.Insert(); err != nil {
			t.Fatal(err)
		}
		if err := ts.SetInt("A", i); err != nil {
			t.Fatal(err)
		}
		if err := ts.SetString("B", "rec"); err != nil {
			t.Fatal(err)
		}
	}

	// Delete records with A < 25.
	deleted := 0
	if err := ts.BeforeFirst(); err != nil {
		t.Fatal(err)
	}
	for {
		ok, err := ts.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		a, err := ts.GetInt("A")
		if err != nil {
			t.Fatal(err)
		}
		if a < 25 {
			if err := ts.Delete(); err != nil {
				t.Fatal(err)
			}
			deleted++
		}
	}
	if deleted != 25 {
		t.Errorf("deleted %d, want 25", deleted)
	}

	// Remaining must all have A >= 25.
	remaining := 0
	if err := ts.BeforeFirst(); err != nil {
		t.Fatal(err)
	}
	for {
		ok, err := ts.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		a, err := ts.GetInt("A")
		if err != nil {
			t.Fatal(err)
		}
		if a < 25 {
			t.Errorf("record with A=%d should have been deleted", a)
		}
		remaining++
	}
	if remaining != 25 {
		t.Errorf("remaining %d, want 25", remaining)
	}
	if err := ts.Close(); err != nil {
		t.Fatal(err)
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestSelectAndProjectScan(t *testing.T) {
	tr := newTx(t)
	layout := record.NewLayout(abSchema())
	ts, err := NewTableScan(tr, "selproj", layout)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		_ = ts.Insert()
		_ = ts.SetInt("A", i)
		_ = ts.SetString("B", "row")
	}

	// SELECT A,B WHERE A = 7
	pred := NewPredicateFromTerm(NewTerm(
		NewFieldExpression("A"),
		NewConstExpression(NewIntConstant(7)),
	))
	sel := NewSelectScan(ts, pred)
	proj := NewProjectScan(sel, []string{"A"})
	if err := proj.BeforeFirst(); err != nil { // rewind the reused table scan
		t.Fatal(err)
	}

	matches := 0
	for {
		ok, err := proj.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		a, err := proj.GetInt("A")
		if err != nil {
			t.Fatal(err)
		}
		if a != 7 {
			t.Errorf("select returned A=%d, want 7", a)
		}
		// Projected-away field must error.
		if _, err := proj.GetString("B"); err == nil {
			t.Error("projected-away field B should be inaccessible")
		}
		matches++
	}
	if matches != 1 {
		t.Errorf("got %d matches, want 1", matches)
	}
	_ = proj.Close()
	_ = tr.Commit()
}

func TestProductScan(t *testing.T) {
	tr := newTx(t)

	depts := record.NewSchema()
	depts.AddIntField("did")
	layoutD := record.NewLayout(depts)
	tsD, err := NewTableScan(tr, "depts", layoutD)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		_ = tsD.Insert()
		_ = tsD.SetInt("did", i)
	}
	_ = tsD.Close()

	studs := record.NewSchema()
	studs.AddIntField("sid")
	layoutS := record.NewLayout(studs)
	tsS, err := NewTableScan(tr, "studs", layoutS)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		_ = tsS.Insert()
		_ = tsS.SetInt("sid", i)
	}
	_ = tsS.Close()

	d2, _ := NewTableScan(tr, "depts", layoutD)
	s2, _ := NewTableScan(tr, "studs", layoutS)
	prod, err := NewProductScan(d2, s2)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for {
		ok, err := prod.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		count++
	}
	if count != 12 { // 3 depts x 4 studs
		t.Errorf("product cardinality = %d, want 12", count)
	}
	_ = prod.Close()
	_ = tr.Commit()
}
