package metadata

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
	"github.com/TKTHdev/bananaboatdb/query"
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

func TestTableMgrCreateAndGetLayout(t *testing.T) {
	tr := newTx(t)
	tm, err := NewTableMgr(true, tr)
	if err != nil {
		t.Fatal(err)
	}

	sch := record.NewSchema()
	sch.AddIntField("A")
	sch.AddStringField("B", 9)
	if err := tm.CreateTable("MyTable", sch, tr); err != nil {
		t.Fatal(err)
	}

	layout, err := tm.GetLayout("MyTable", tr)
	if err != nil {
		t.Fatal(err)
	}
	sch2 := layout.GetSchema()

	if layout.GetSlotSize() <= 0 {
		t.Errorf("slot size should be positive, got %d", layout.GetSlotSize())
	}
	if !sch2.HasField("A") || !sch2.HasField("B") {
		t.Error("loaded schema should have fields A and B")
	}
	if sch2.Type("A") != record.Integer || sch2.Type("B") != record.Varchar {
		t.Errorf("types: A=%d B=%d", sch2.Type("A"), sch2.Type("B"))
	}
	if sch2.Length("B") != 9 {
		t.Errorf("B length = %d, want 9", sch2.Length("B"))
	}

	expected := record.NewLayout(sch)
	if layout.GetOffset("A") != expected.GetOffset("A") ||
		layout.GetOffset("B") != expected.GetOffset("B") ||
		layout.GetSlotSize() != expected.GetSlotSize() {
		t.Error("loaded layout offsets/slotsize should match a freshly computed layout")
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestMetadataMgrViewAndStats(t *testing.T) {
	tr := newTx(t)
	mdm, err := NewMetadataMgr(true, tr)
	if err != nil {
		t.Fatal(err)
	}

	sch := record.NewSchema()
	sch.AddIntField("A")
	sch.AddStringField("B", 9)
	if err := mdm.CreateTable("T1", sch, tr); err != nil {
		t.Fatal(err)
	}

	// View round-trip.
	if err := mdm.CreateView("V1", "select A from T1", tr); err != nil {
		t.Fatal(err)
	}
	def, ok, err := mdm.GetViewDef("V1", tr)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || def != "select A from T1" {
		t.Errorf("GetViewDef = (%q,%v), want (select A from T1,true)", def, ok)
	}
	if _, ok, _ := mdm.GetViewDef("nope", tr); ok {
		t.Error("missing view should report not found")
	}

	// Insert 5 rows, then confirm stats reflect them. T1 did not exist at
	// MetadataMgr construction, so it is not yet cached and will be computed fresh.
	layout, err := mdm.GetLayout("T1", tr)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := query.NewTableScan(tr, "T1", layout)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		if err := ts.Insert(); err != nil {
			t.Fatal(err)
		}
		_ = ts.SetInt("A", i)
		_ = ts.SetString("B", "x")
	}
	_ = ts.Close()

	si, err := mdm.GetStatInfo("T1", layout, tr)
	if err != nil {
		t.Fatal(err)
	}
	if si.RecordsOutput() != 5 {
		t.Errorf("RecordsOutput = %d, want 5", si.RecordsOutput())
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}
