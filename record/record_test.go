package record

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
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

func TestSchemaAddAll(t *testing.T) {
	s1 := NewSchema()
	s1.AddIntField("A")
	s1.AddStringField("B", 9)

	s2 := NewSchema()
	s2.AddIntField("C")
	s2.AddAll(s1)

	if len(s2.Fields()) != 3 {
		t.Fatalf("Fields() len = %d, want 3", len(s2.Fields()))
	}
	for _, f := range []string{"A", "B", "C"} {
		if !s2.HasField(f) {
			t.Errorf("s2 should have field %s", f)
		}
	}
	if s2.Type("A") != Integer || s2.Length("A") != 0 {
		t.Errorf("A: type=%d length=%d", s2.Type("A"), s2.Length("A"))
	}
	if s2.Type("B") != Varchar || s2.Length("B") != 9 {
		t.Errorf("B: type=%d length=%d", s2.Type("B"), s2.Length("B"))
	}
	if s2.Type("C") != Integer || s2.Length("C") != 0 {
		t.Errorf("C: type=%d length=%d", s2.Type("C"), s2.Length("C"))
	}
}

func TestLayoutOffsets(t *testing.T) {
	sch := NewSchema()
	sch.AddIntField("A")
	sch.AddStringField("B", 9)
	layout := NewLayout(sch)

	// Slot: [flag(4)][A(4)][B(MaxLength(9)=10)] => 18 bytes.
	if layout.GetOffset("A") != 4 {
		t.Errorf("offset(A) = %d, want 4", layout.GetOffset("A"))
	}
	if layout.GetOffset("B") != 8 {
		t.Errorf("offset(B) = %d, want 8", layout.GetOffset("B"))
	}
	if layout.GetSlotSize() != 18 {
		t.Errorf("slotsize = %d, want 18", layout.GetSlotSize())
	}
}

func TestRecordPageInsertDeleteScan(t *testing.T) {
	tr := newTx(t)
	sch := NewSchema()
	sch.AddIntField("A")
	sch.AddStringField("B", 9)
	layout := NewLayout(sch)

	blk, err := tr.Append("recpage.tbl")
	if err != nil {
		t.Fatal(err)
	}
	rp, err := NewRecordPage(tr, blk, layout)
	if err != nil {
		t.Fatal(err)
	}
	if err := rp.Format(); err != nil {
		t.Fatal(err)
	}

	// Fill every slot with A = its slot index.
	inserted := 0
	slot, err := rp.InsertAfter(-1)
	if err != nil {
		t.Fatal(err)
	}
	for slot >= 0 {
		if err := rp.SetInt(slot, "A", slot); err != nil {
			t.Fatal(err)
		}
		if err := rp.SetString(slot, "B", "rec"); err != nil {
			t.Fatal(err)
		}
		inserted++
		if slot, err = rp.InsertAfter(slot); err != nil {
			t.Fatal(err)
		}
	}
	if inserted == 0 {
		t.Fatal("expected to insert at least one record")
	}

	// Delete records with A < 5.
	deleted := 0
	slot, err = rp.NextAfter(-1)
	if err != nil {
		t.Fatal(err)
	}
	for slot >= 0 {
		a, err := rp.GetInt(slot, "A")
		if err != nil {
			t.Fatal(err)
		}
		if a < 5 {
			if err := rp.Delete(slot); err != nil {
				t.Fatal(err)
			}
			deleted++
		}
		if slot, err = rp.NextAfter(slot); err != nil {
			t.Fatal(err)
		}
	}
	if deleted != 5 {
		t.Errorf("deleted %d records, want 5", deleted)
	}

	// Remaining records must all have A >= 5.
	remaining := 0
	slot, err = rp.NextAfter(-1)
	if err != nil {
		t.Fatal(err)
	}
	for slot >= 0 {
		a, err := rp.GetInt(slot, "A")
		if err != nil {
			t.Fatal(err)
		}
		if a < 5 {
			t.Errorf("slot %d still has A=%d (< 5)", slot, a)
		}
		remaining++
		if slot, err = rp.NextAfter(slot); err != nil {
			t.Fatal(err)
		}
	}
	if remaining != inserted-5 {
		t.Errorf("remaining = %d, want %d", remaining, inserted-5)
	}

	tr.Unpin(blk)
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}
