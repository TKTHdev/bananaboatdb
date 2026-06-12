package buffer

import (
	"errors"
	"testing"
	"time"

	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

func deps(t *testing.T) (*file.FileMgr, *log.LogMgr) {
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
	return fm, lm
}

func mustPin(t *testing.T, bm *Mgr, blk file.BlockID) *Buffer {
	t.Helper()
	b, err := bm.Pin(blk)
	if err != nil {
		t.Fatalf("Pin(%v): %v", blk, err)
	}
	return b
}

func TestAvailableStartsAtPoolSize(t *testing.T) {
	fm, lm := deps(t)
	if bm := NewBufferMgr(fm, lm, 3); bm.Available() != 3 {
		t.Errorf("Available = %d, want 3", bm.Available())
	}
}

func TestPinDecreasesAvailable(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 3)
	fm.Append("test.tbl")
	mustPin(t, bm, file.NewBlockID("test.tbl", 0))
	if bm.Available() != 2 {
		t.Errorf("Available = %d, want 2", bm.Available())
	}
}

func TestUnpinIncreasesAvailable(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 3)
	fm.Append("test.tbl")
	b := mustPin(t, bm, file.NewBlockID("test.tbl", 0))
	bm.Unpin(b)
	if bm.Available() != 3 {
		t.Errorf("Available = %d, want 3", bm.Available())
	}
}

func TestPinSameBlockNoDoubleDec(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 3)
	fm.Append("test.tbl")
	blk := file.NewBlockID("test.tbl", 0)
	mustPin(t, bm, blk)
	mustPin(t, bm, blk)
	if bm.Available() != 2 {
		t.Errorf("Available = %d, want 2", bm.Available())
	}
}

func TestPinExhaustedAborts(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 2)
	bm.SetMaxWait(50 * time.Millisecond) // keep the test fast
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	mustPin(t, bm, file.NewBlockID("test.tbl", 0))
	mustPin(t, bm, file.NewBlockID("test.tbl", 1))
	if _, err := bm.Pin(file.NewBlockID("test.tbl", 2)); !errors.Is(err, ErrBufferAbort) {
		t.Errorf("expected ErrBufferAbort, got %v", err)
	}
}

func TestPinnedBufferReturnsBlock(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 3)
	fm.Append("test.tbl")
	blk := file.NewBlockID("test.tbl", 0)
	b := mustPin(t, bm, blk)
	if b.Block() == nil || !b.Block().Equals(blk) {
		t.Error("pinned buffer should reference the requested block")
	}
}

func TestUnpinThenRePinReuses(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgr(fm, lm, 1)
	fm.Append("test.tbl")
	fm.Append("test.tbl")
	blk0 := file.NewBlockID("test.tbl", 0)
	b0 := mustPin(t, bm, blk0)
	_ = b0.Contents().SetInt(0, 42)
	b0.SetModified(1, 0)
	bm.Unpin(b0)

	b1 := mustPin(t, bm, file.NewBlockID("test.tbl", 1))
	bm.Unpin(b1)

	again := mustPin(t, bm, blk0)
	if again.Contents().GetInt(0) != 42 {
		t.Errorf("re-pinned block 0 = %d, want 42", again.Contents().GetInt(0))
	}
}

func TestHashTableEvictionMaintainsMapping(t *testing.T) {
	fm, lm := deps(t)
	bm := NewBufferMgrWithHashTable(fm, lm, 1)
	fm.Append("test.tbl")
	fm.Append("test.tbl")
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	bm.Unpin(mustPin(t, bm, blk0))
	bm.Unpin(mustPin(t, bm, blk1))
	again := mustPin(t, bm, blk0)
	if again.Block() == nil || !again.Block().Equals(blk0) {
		t.Error("re-pinning block 0 after eviction should return a buffer for block 0")
	}
}

func TestFIFOEvictsOldestUnpinned(t *testing.T) {
	fm, lm := deps(t)
	bm := NewFIFOBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	bm.Unpin(b0)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if b2 != b0 {
		t.Error("FIFO should evict/reuse the oldest frame first")
	}
	if !b1.Block().Equals(blk1) {
		t.Error("newer frame should remain untouched")
	}
}

func TestFIFOUsesFreeFrameBeforeEviction(t *testing.T) {
	fm, lm := deps(t)
	bm := NewFIFOBufferMgr(fm, lm, 2)
	fm.Append("test.tbl")
	fm.Append("test.tbl")
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	b0 := mustPin(t, bm, blk0)
	bm.Unpin(b0)
	b1 := mustPin(t, bm, blk1)
	if b0 == b1 {
		t.Error("second distinct block should use a different free frame")
	}
	if again := mustPin(t, bm, blk0); again != b0 {
		t.Error("original block should still be resident when a free frame existed")
	}
}

func TestFIFODoesNotEvictPinnedOldest(t *testing.T) {
	fm, lm := deps(t)
	bm := NewFIFOBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if !b0.Block().Equals(blk0) {
		t.Error("pinned oldest block should not be evicted")
	}
	if !b2.Block().Equals(blk2) {
		t.Error("newly pinned buffer should hold requested block")
	}
}

func TestLRUEvictsLeastRecentlyUnpinned(t *testing.T) {
	fm, lm := deps(t)
	bm := NewLRUBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	bm.Unpin(b0) // older unpin
	bm.Unpin(b1) // more recent unpin
	b2 := mustPin(t, bm, blk2)
	if b2 != b0 {
		t.Error("LRU should reuse the least recently unpinned frame")
	}
	if !b1.Block().Equals(blk1) {
		t.Error("more recently unpinned frame should remain untouched")
	}
}

func TestLRUDoesNotEvictPinnedLeastRecent(t *testing.T) {
	fm, lm := deps(t)
	bm := NewLRUBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if !b0.Block().Equals(blk0) {
		t.Error("pinned block should not be evicted")
	}
	if b2 != b1 {
		t.Error("LRU should reuse the only unpinned frame")
	}
}

func TestClockStartsScanAfterPreviousReplacement(t *testing.T) {
	fm, lm := deps(t)
	bm := NewClockBufferMgr(fm, lm, 4)
	for i := 0; i < 6; i++ {
		fm.Append("test.tbl")
	}
	blk := func(n int) file.BlockID { return file.NewBlockID("test.tbl", n) }
	b0 := mustPin(t, bm, blk(0))
	b1 := mustPin(t, bm, blk(1))
	b2 := mustPin(t, bm, blk(2))
	b3 := mustPin(t, bm, blk(3))
	bm.Unpin(b0)
	bm.Unpin(b1)
	bm.Unpin(b2)
	bm.Unpin(b3)
	b4 := mustPin(t, bm, blk(4))
	bm.Unpin(b4)
	b5 := mustPin(t, bm, blk(5))
	if b4 != b0 {
		t.Error("first replacement should use the first unpinned frame from the hand")
	}
	if b5 != b1 {
		t.Error("second replacement should resume scan after the previous victim")
	}
}

func TestClockDoesNotEvictPinnedFrame(t *testing.T) {
	fm, lm := deps(t)
	bm := NewClockBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if !b0.Block().Equals(blk0) {
		t.Error("pinned frame should not be evicted")
	}
	if b2 != b1 {
		t.Error("clock should reuse the only unpinned frame")
	}
}

func TestCleanFirstPrefersCleanUnpinned(t *testing.T) {
	fm, lm := deps(t)
	bm := NewCleanFirstBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	_ = b0.Contents().SetInt(0, 123)
	b0.SetModified(1, -1) // block 0 dirty, block 1 clean
	bm.Unpin(b0)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if b2 != b1 {
		t.Error("should evict clean frame before dirty frame")
	}
	if !b0.Block().Equals(blk0) {
		t.Error("dirty frame should remain resident when clean victim exists")
	}
}

func TestCleanFirstFallsBackToDirty(t *testing.T) {
	fm, lm := deps(t)
	bm := NewCleanFirstBufferMgr(fm, lm, 2)
	for i := 0; i < 3; i++ {
		fm.Append("test.tbl")
	}
	blk0 := file.NewBlockID("test.tbl", 0)
	blk1 := file.NewBlockID("test.tbl", 1)
	blk2 := file.NewBlockID("test.tbl", 2)
	b0 := mustPin(t, bm, blk0)
	b1 := mustPin(t, bm, blk1)
	_ = b0.Contents().SetInt(0, 11)
	b0.SetModified(1, -1)
	_ = b1.Contents().SetInt(0, 22)
	b1.SetModified(1, -1)
	bm.Unpin(b0)
	bm.Unpin(b1)
	b2 := mustPin(t, bm, blk2)
	if b2 != b0 && b2 != b1 {
		t.Error("should fall back to replacing an unpinned dirty frame")
	}
	if !b2.Block().Equals(blk2) {
		t.Error("chosen victim should now hold requested block")
	}
}
