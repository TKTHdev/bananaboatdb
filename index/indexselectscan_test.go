package index

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
)

func TestIndexSelectScanReturnsMatchingRows(t *testing.T) {
	tr := newTx(t)

	// Build a small data table: fields id (int) and major (int, the indexed col).
	dataSch := record.NewSchema()
	dataSch.AddIntField("id")
	dataSch.AddIntField("major")
	dataLayout := record.NewLayout(dataSch)
	data, err := query.NewTableScan(tr, "students", dataLayout)
	if err != nil {
		t.Fatal(err)
	}

	// Build the index over "major" and populate it as we insert rows.
	idx := NewHashIndex(tr, "idx_major", idxLayout(true))
	rows := []struct{ id, major int }{
		{1, 10}, {2, 20}, {3, 10}, {4, 30}, {5, 10}, {6, 20},
	}
	if err := data.BeforeFirst(); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := data.Insert(); err != nil {
			t.Fatal(err)
		}
		if err := data.SetInt("id", r.id); err != nil {
			t.Fatal(err)
		}
		if err := data.SetInt("major", r.major); err != nil {
			t.Fatal(err)
		}
		if err := idx.Insert(query.NewIntConstant(r.major), data.GetRid()); err != nil {
			t.Fatal(err)
		}
	}

	// Select all rows with major = 10.
	target := query.NewIntConstant(10)
	scan, err := NewIndexSelectScan(data, idx, target)
	if err != nil {
		t.Fatal(err)
	}

	gotIDs := map[int]bool{}
	for {
		ok, err := scan.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		major, err := scan.GetInt("major")
		if err != nil {
			t.Fatal(err)
		}
		if major != 10 {
			t.Errorf("scan returned row with major=%d, want 10", major)
		}
		id, err := scan.GetInt("id")
		if err != nil {
			t.Fatal(err)
		}
		gotIDs[id] = true
	}

	for _, want := range []int{1, 3, 5} {
		if !gotIDs[want] {
			t.Errorf("expected id %d in result, got %v", want, gotIDs)
		}
	}
	if len(gotIDs) != 3 {
		t.Errorf("got %d matching rows %v, want 3", len(gotIDs), gotIDs)
	}

	if !scan.HasField("major") {
		t.Error("HasField(major) = false, want true")
	}
	if err := scan.Close(); err != nil {
		t.Fatal(err)
	}
	_ = tr.Commit()
}
