package tx

import (
	"testing"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

func txDeps(t *testing.T) (*file.FileMgr, *log.LogMgr, *buffer.Mgr) {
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
	return fm, lm, bm
}

func newTx(t *testing.T, fm *file.FileMgr, lm *log.LogMgr, bm *buffer.Mgr) *Transaction {
	t.Helper()
	tx, err := NewTransaction(fm, lm, bm)
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

// txFile returns a per-test-unique filename so blocks don't collide in the
// process-global lock table.
func txFile(t *testing.T) string { return "txtest_" + t.Name() + ".tbl" }

func mustAppendPin(t *testing.T, tx *Transaction, fn string) file.BlockID {
	t.Helper()
	blk, err := tx.Append(fn)
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Pin(blk); err != nil {
		t.Fatal(err)
	}
	return blk
}

func getInt(t *testing.T, tx *Transaction, blk file.BlockID, off int) int {
	t.Helper()
	v, err := tx.GetInt(blk, off)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func getString(t *testing.T, tx *Transaction, blk file.BlockID, off int) string {
	t.Helper()
	v, err := tx.GetString(blk, off)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTransactionSetIntGetInt(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx, fn)
	if err := tx.SetInt(blk, 0, 42, true); err != nil {
		t.Fatal(err)
	}
	if got := getInt(t, tx, blk, 0); got != 42 {
		t.Errorf("GetInt(0) = %d, want 42", got)
	}
	if err := tx.SetInt(blk, 80, -7, true); err != nil {
		t.Fatal(err)
	}
	if got := getInt(t, tx, blk, 80); got != -7 {
		t.Errorf("GetInt(80) = %d, want -7", got)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactionSetStringGetString(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx, fn)
	if err := tx.SetString(blk, 0, "hello", true); err != nil {
		t.Fatal(err)
	}
	if got := getString(t, tx, blk, 0); got != "hello" {
		t.Errorf("GetString(0) = %q, want hello", got)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestTransactionCommitPersists(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 999, true)
	_ = tx1.SetString(blk, 80, "persisted", true)
	if err := tx1.Commit(); err != nil {
		t.Fatal(err)
	}

	tx2 := newTx(t, fm, lm, bm)
	if err := tx2.Pin(blk); err != nil {
		t.Fatal(err)
	}
	if got := getInt(t, tx2, blk, 0); got != 999 {
		t.Errorf("GetInt(0) = %d, want 999", got)
	}
	if got := getString(t, tx2, blk, 80); got != "persisted" {
		t.Errorf("GetString(80) = %q, want persisted", got)
	}
	_ = tx2.Commit()
}

func TestTransactionRollbackUndoesInt(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 100, true)
	_ = tx1.Commit()

	tx2 := newTx(t, fm, lm, bm)
	_ = tx2.Pin(blk)
	_ = tx2.SetInt(blk, 0, 200, true)
	if got := getInt(t, tx2, blk, 0); got != 200 {
		t.Errorf("pre-rollback GetInt(0) = %d, want 200", got)
	}
	if err := tx2.Rollback(); err != nil {
		t.Fatal(err)
	}

	tx3 := newTx(t, fm, lm, bm)
	_ = tx3.Pin(blk)
	if got := getInt(t, tx3, blk, 0); got != 100 {
		t.Errorf("post-rollback GetInt(0) = %d, want 100", got)
	}
	_ = tx3.Commit()
}

func TestTransactionRollbackUndoesString(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetString(blk, 0, "original", true)
	_ = tx1.Commit()

	tx2 := newTx(t, fm, lm, bm)
	_ = tx2.Pin(blk)
	_ = tx2.SetString(blk, 0, "changed", true)
	_ = tx2.Rollback()

	tx3 := newTx(t, fm, lm, bm)
	_ = tx3.Pin(blk)
	if got := getString(t, tx3, blk, 0); got != "original" {
		t.Errorf("post-rollback GetString(0) = %q, want original", got)
	}
	_ = tx3.Commit()
}

func TestTransactionAppendAndSize(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx := newTx(t, fm, lm, bm)
	if n, _ := tx.Size(fn); n != 0 {
		t.Errorf("initial Size = %d, want 0", n)
	}
	blk0, _ := tx.Append(fn)
	if n, _ := tx.Size(fn); n != 1 || blk0.Number() != 0 {
		t.Errorf("after first append: Size=%d blk=%d", n, blk0.Number())
	}
	blk1, _ := tx.Append(fn)
	if n, _ := tx.Size(fn); n != 2 || blk1.Number() != 1 {
		t.Errorf("after second append: Size=%d blk=%d", n, blk1.Number())
	}
	_ = tx.Commit()
}

func TestRecoveryAfterCommitAndRollback(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 10, true)
	_ = tx1.SetInt(blk, 80, 20, true)
	_ = tx1.Commit()

	tx2 := newTx(t, fm, lm, bm)
	_ = tx2.Pin(blk)
	_ = tx2.SetInt(blk, 0, 50, true)
	_ = tx2.Commit()

	tx3 := newTx(t, fm, lm, bm)
	_ = tx3.Pin(blk)
	_ = tx3.SetInt(blk, 80, 999, true)
	_ = tx3.Rollback()

	txRec := newTx(t, fm, lm, bm)
	if err := txRec.Recover(); err != nil {
		t.Fatal(err)
	}

	txRead := newTx(t, fm, lm, bm)
	_ = txRead.Pin(blk)
	if got := getInt(t, txRead, blk, 0); got != 50 {
		t.Errorf("offset 0 = %d, want 50 (tx2 committed)", got)
	}
	if got := getInt(t, txRead, blk, 80); got != 20 {
		t.Errorf("offset 80 = %d, want 20 (tx3 rolled back)", got)
	}
	_ = txRead.Commit()
}

func TestRecoveryWritesCheckpointRecord(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 1, true)
	_ = tx1.Commit()

	txRec := newTx(t, fm, lm, bm)
	if err := txRec.Recover(); err != nil {
		t.Fatal(err)
	}

	it, err := lm.Backward()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for {
		bytes, ok := it.Next()
		if !ok {
			break
		}
		if CreateLogRecord(bytes).Op() == OpCheckpoint {
			found = true
			break
		}
	}
	if !found {
		t.Error("log should contain a CHECKPOINT record after recovery")
	}
}

func TestRecoveryIdempotent(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)
	tx1 := newTx(t, fm, lm, bm)
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 77, true)
	_ = tx1.SetString(blk, 80, "stable", true)
	_ = tx1.Commit()

	r1 := newTx(t, fm, lm, bm)
	if err := r1.Recover(); err != nil {
		t.Fatal(err)
	}
	r2 := newTx(t, fm, lm, bm)
	if err := r2.Recover(); err != nil {
		t.Fatal(err)
	}

	txRead := newTx(t, fm, lm, bm)
	_ = txRead.Pin(blk)
	if got := getInt(t, txRead, blk, 0); got != 77 {
		t.Errorf("GetInt(0) = %d, want 77", got)
	}
	if got := getString(t, txRead, blk, 80); got != "stable" {
		t.Errorf("GetString(80) = %q, want stable", got)
	}
	_ = txRead.Commit()
}

// Undo-redo uses a no-force policy: committed data is not flushed at commit but
// is replayed during recovery. We commit through an undo-redo transaction, then
// "restart" with a fresh buffer pool (so the dirty page is gone) and confirm the
// redo pass restores the committed value to disk.
func TestUndoRedoRecoveryRedoesCommitted(t *testing.T) {
	fm, lm, bm := txDeps(t)
	fn := txFile(t)

	tx1, err := NewTransactionWithRecovery(fm, lm, bm, true)
	if err != nil {
		t.Fatal(err)
	}
	blk := mustAppendPin(t, tx1, fn)
	_ = tx1.SetInt(blk, 0, 1234, true)
	if err := tx1.Commit(); err != nil { // no-force: not flushed to disk
		t.Fatal(err)
	}

	// Simulate a restart: a fresh buffer pool reads the (un-flushed) block from
	// disk, so the committed value is initially absent.
	bm2 := buffer.NewBufferMgr(fm, lm, 8)
	probe := newTx(t, fm, lm, bm2)
	_ = probe.Pin(blk)
	if got := getInt(t, probe, blk, 0); got == 1234 {
		t.Fatal("precondition failed: committed value should not be on disk before redo")
	}
	_ = probe.Commit()

	// Recover with an undo-redo transaction: the redo pass replays the commit.
	txRec, err := NewTransactionWithRecovery(fm, lm, bm2, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := txRec.Recover(); err != nil {
		t.Fatal(err)
	}
	// The facade commits the recovery transaction to release locks acquired
	// during the redo pass.
	if err := txRec.Commit(); err != nil {
		t.Fatal(err)
	}

	bm3 := buffer.NewBufferMgr(fm, lm, 8)
	txRead := newTx(t, fm, lm, bm3)
	_ = txRead.Pin(blk)
	if got := getInt(t, txRead, blk, 0); got != 1234 {
		t.Errorf("after redo GetInt(0) = %d, want 1234", got)
	}
	_ = txRead.Commit()
}
