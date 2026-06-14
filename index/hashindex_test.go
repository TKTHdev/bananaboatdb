package index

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

// idxLayout builds the three-field index-record layout. dataInt selects an int
// or string "dataval" field.
func idxLayout(dataInt bool) *record.Layout {
	sch := record.NewSchema()
	sch.AddIntField("block")
	sch.AddIntField("id")
	if dataInt {
		sch.AddIntField("dataval")
	} else {
		sch.AddStringField("dataval", 12)
	}
	return record.NewLayout(sch)
}

// collectRids gathers the RIDs the index returns for searchkey.
func collectRids(t *testing.T, idx Index, searchkey query.Constant) []record.RID {
	t.Helper()
	if err := idx.BeforeFirst(searchkey); err != nil {
		t.Fatal(err)
	}
	var rids []record.RID
	for {
		ok, err := idx.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		rid, err := idx.GetDataRid()
		if err != nil {
			t.Fatal(err)
		}
		rids = append(rids, rid)
	}
	return rids
}

func containsRid(rids []record.RID, want record.RID) bool {
	for _, r := range rids {
		if r.Equals(want) {
			return true
		}
	}
	return false
}

func TestHashIndexInsertAndLookupInt(t *testing.T) {
	tr := newTx(t)
	idx := NewHashIndex(tr, "idx_int", idxLayout(true))

	entries := map[int][]record.RID{
		10: {record.NewRID(0, 1), record.NewRID(2, 3)},
		20: {record.NewRID(1, 0)},
		// Same hashCode/bucket family but distinct keys must not collide.
		110: {record.NewRID(5, 5)},
	}
	for val, rids := range entries {
		for _, rid := range rids {
			if err := idx.Insert(query.NewIntConstant(val), rid); err != nil {
				t.Fatal(err)
			}
		}
	}

	for val, want := range entries {
		got := collectRids(t, idx, query.NewIntConstant(val))
		if len(got) != len(want) {
			t.Fatalf("key %d: got %d rids %v, want %d %v", val, len(got), got, len(want), want)
		}
		for _, w := range want {
			if !containsRid(got, w) {
				t.Errorf("key %d: missing rid %v in %v", val, w, got)
			}
		}
	}

	if err := idx.Close(); err != nil {
		t.Fatal(err)
	}
	_ = tr.Commit()
}

func TestHashIndexDelete(t *testing.T) {
	tr := newTx(t)
	idx := NewHashIndex(tr, "idx_del", idxLayout(true))

	key := query.NewIntConstant(42)
	r1 := record.NewRID(0, 0)
	r2 := record.NewRID(0, 1)
	r3 := record.NewRID(1, 2)
	for _, r := range []record.RID{r1, r2, r3} {
		if err := idx.Insert(key, r); err != nil {
			t.Fatal(err)
		}
	}

	if err := idx.Delete(key, r2); err != nil {
		t.Fatal(err)
	}

	got := collectRids(t, idx, key)
	if len(got) != 2 {
		t.Fatalf("after delete got %d rids %v, want 2", len(got), got)
	}
	if containsRid(got, r2) {
		t.Errorf("deleted rid %v still present in %v", r2, got)
	}
	if !containsRid(got, r1) || !containsRid(got, r3) {
		t.Errorf("non-deleted rids missing: %v", got)
	}
	_ = idx.Close()
	_ = tr.Commit()
}

func TestHashIndexStringKeys(t *testing.T) {
	tr := newTx(t)
	idx := NewHashIndex(tr, "idx_str", idxLayout(false))

	alice := query.NewStringConstant("alice")
	bob := query.NewStringConstant("bob")
	if err := idx.Insert(alice, record.NewRID(0, 0)); err != nil {
		t.Fatal(err)
	}
	if err := idx.Insert(alice, record.NewRID(0, 1)); err != nil {
		t.Fatal(err)
	}
	if err := idx.Insert(bob, record.NewRID(1, 0)); err != nil {
		t.Fatal(err)
	}

	if got := collectRids(t, idx, alice); len(got) != 2 {
		t.Errorf("alice: got %d rids %v, want 2", len(got), got)
	}
	if got := collectRids(t, idx, bob); len(got) != 1 {
		t.Errorf("bob: got %d rids %v, want 1", len(got), got)
	}
	if got := collectRids(t, idx, query.NewStringConstant("carol")); len(got) != 0 {
		t.Errorf("carol: got %d rids %v, want 0", len(got), got)
	}
	_ = idx.Close()
	_ = tr.Commit()
}

func TestHashCodeAndBucket(t *testing.T) {
	if got := hashCode(query.NewIntConstant(-5)); got != -5 {
		t.Errorf("hashCode(-5) = %d, want -5", got)
	}
	// Bucket index must be non-negative even for negative hash codes.
	if b := bucketIndex(query.NewIntConstant(-5)); b < 0 || b >= numBuckets {
		t.Errorf("bucketIndex(-5) = %d, out of range", b)
	}
	// "ab" => 31*'a' + 'b' = 31*97 + 98 = 3105.
	if got := hashCode(query.NewStringConstant("ab")); got != 3105 {
		t.Errorf("hashCode(\"ab\") = %d, want 3105", got)
	}
}
