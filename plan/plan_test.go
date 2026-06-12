package plan

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
	"github.com/TKTHdev/bananaboatdb/metadata"
	"github.com/TKTHdev/bananaboatdb/tx"
)

func newPlanner(t *testing.T) (*Planner, *tx.Transaction) {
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
	mdm, err := metadata.NewMetadataMgr(true, tr)
	if err != nil {
		t.Fatal(err)
	}
	planner := NewPlanner(NewBasicQueryPlanner(mdm), NewBasicUpdatePlanner(mdm))
	return planner, tr
}

func TestPlannerCreateInsertSelect(t *testing.T) {
	pl, tr := newPlanner(t)

	if _, err := pl.ExecuteUpdate("create table T (A int, B varchar(9))", tr); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		cmd := "insert into T (A, B) values (" + itoa(i) + ", 'rec')"
		n, err := pl.ExecuteUpdate(cmd, tr)
		if err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
		if n != 1 {
			t.Errorf("insert affected %d rows, want 1", n)
		}
	}

	// SELECT A, B FROM T WHERE A = 3
	p, err := pl.CreateQueryPlan("select A, B from T where A = 3", tr)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Open()
	if err != nil {
		t.Fatal(err)
	}
	matches := 0
	for {
		ok, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		a, err := s.GetInt("a")
		if err != nil {
			t.Fatal(err)
		}
		if a != 3 {
			t.Errorf("selected A=%d, want 3", a)
		}
		b, err := s.GetString("b")
		if err != nil {
			t.Fatal(err)
		}
		if b != "rec" {
			t.Errorf("selected B=%q, want rec", b)
		}
		matches++
	}
	if matches != 1 {
		t.Errorf("got %d matching rows, want 1", matches)
	}
	_ = s.Close()

	// UPDATE then DELETE.
	n, err := pl.ExecuteUpdate("update T set B = 'upd' where A = 3", tr)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("update affected %d rows, want 1", n)
	}
	n, err = pl.ExecuteUpdate("delete from T where A = 0", tr)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("delete affected %d rows, want 1", n)
	}

	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	return string(buf[pos:])
}
