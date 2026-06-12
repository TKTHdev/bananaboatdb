package log

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/file"
)

func createLogRecord(s string, n int) []byte {
	npos := file.MaxLength(len(s))
	b := make([]byte, npos+4)
	p := file.NewPageFromBytes(b)
	_ = p.SetString(0, s)
	_ = p.SetInt(npos, n)
	return b
}

// collectBackward reads every record newest-first and decodes (string, int).
func collectBackward(t *testing.T, lm *LogMgr) []struct {
	s string
	n int
} {
	t.Helper()
	it, err := lm.Backward()
	if err != nil {
		t.Fatal(err)
	}
	var out []struct {
		s string
		n int
	}
	for {
		rec, ok := it.Next()
		if !ok {
			break
		}
		p := file.NewPageFromBytes(rec)
		s := p.GetString(0)
		n := p.GetInt(file.MaxLength(len(s)))
		out = append(out, struct {
			s string
			n int
		}{s, n})
	}
	if it.Err() != nil {
		t.Fatal(it.Err())
	}
	return out
}

func TestLogMgrCreateAndIterate(t *testing.T) {
	fm, err := file.NewFileMgr(t.TempDir(), 400)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	lm, err := NewLogMgr(fm, "simpledb.log")
	if err != nil {
		t.Fatal(err)
	}

	for i := 1; i <= 35; i++ {
		if _, err := lm.Append(createLogRecord("record"+itoa(i), i+100)); err != nil {
			t.Fatal(err)
		}
	}

	records := collectBackward(t, lm)
	if len(records) != 35 {
		t.Fatalf("got %d records, want 35", len(records))
	}
	if records[0].s != "record35" || records[0].n != 135 {
		t.Errorf("newest = %+v, want {record35 135}", records[0])
	}
	if last := records[len(records)-1]; last.s != "record1" || last.n != 101 {
		t.Errorf("oldest = %+v, want {record1 101}", last)
	}

	for i := 36; i <= 70; i++ {
		if _, err := lm.Append(createLogRecord("record"+itoa(i), i+100)); err != nil {
			t.Fatal(err)
		}
	}
	if err := lm.Flush(65); err != nil {
		t.Fatal(err)
	}

	records = collectBackward(t, lm)
	if len(records) != 70 {
		t.Fatalf("got %d records, want 70", len(records))
	}
	if records[0].s != "record70" || records[0].n != 170 {
		t.Errorf("newest = %+v, want {record70 170}", records[0])
	}
	if last := records[len(records)-1]; last.s != "record1" || last.n != 101 {
		t.Errorf("oldest = %+v, want {record1 101}", last)
	}
}

// Forward iteration walks blocks in chronological (ascending) order. Within a
// single block, records are yielded newest-first because they are physically
// laid out from the boundary toward the end of the block. This mirrors the
// original AyeAyeDB behavior. We therefore assert that every record is present
// exactly once and that block-level chronology holds (record1, in the first
// block, is yielded before record70, in the last block).
func TestLogMgrForwardYieldsAllRecordsBlockChronological(t *testing.T) {
	fm, err := file.NewFileMgr(t.TempDir(), 400)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	lm, err := NewLogMgr(fm, "simpledb.log")
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 70; i++ {
		if _, err := lm.Append(createLogRecord("record"+itoa(i), i+100)); err != nil {
			t.Fatal(err)
		}
	}
	it, err := lm.Forward()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	order := 0
	idxRecord1, idxRecord70 := -1, -1
	for {
		rec, ok := it.Next()
		if !ok {
			break
		}
		p := file.NewPageFromBytes(rec)
		s := p.GetString(0)
		seen[s]++
		if s == "record1" {
			idxRecord1 = order
		}
		if s == "record70" {
			idxRecord70 = order
		}
		order++
	}
	if it.Err() != nil {
		t.Fatal(it.Err())
	}
	if len(seen) != 70 {
		t.Fatalf("forward yielded %d distinct records, want 70", len(seen))
	}
	for i := 1; i <= 70; i++ {
		if seen["record"+itoa(i)] != 1 {
			t.Errorf("record%d appeared %d times, want 1", i, seen["record"+itoa(i)])
		}
	}
	if idxRecord1 >= idxRecord70 {
		t.Errorf("expected record1 (first block) before record70 (last block): idx %d vs %d", idxRecord1, idxRecord70)
	}
}

// itoa avoids importing strconv just for the simple positive-int case here.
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
