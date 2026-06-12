package tx

import (
	"sync"
	"time"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/concurrency"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

const endOfFile = -1

// Logf receives diagnostic messages (transaction start/commit/rollback). It is a
// no-op by default; set it (e.g. to log.Printf) to enable output, as the SimpleDB
// facade does.
var Logf = func(string, ...interface{}) {}

// Package-level transaction state, shared across all transactions.
var (
	txStateMu      sync.Mutex
	checkpointCond = sync.NewCond(&txStateMu)
	nextTxNum      int
	runningTxns    = map[int]bool{}
	checkpointing  bool
)

// beginTx waits out any in-progress quiescent checkpoint, then allocates and
// registers a fresh transaction number.
func beginTx() int {
	txStateMu.Lock()
	defer txStateMu.Unlock()
	for checkpointing {
		checkpointCond.Wait()
	}
	nextTxNum++
	n := nextTxNum
	runningTxns[n] = true
	Logf("new transaction: %d", n)
	return n
}

func endTx(n int) {
	txStateMu.Lock()
	delete(runningTxns, n)
	txStateMu.Unlock()
}

// RunningTxns returns a snapshot of the currently running transaction numbers.
func RunningTxns() []int {
	txStateMu.Lock()
	defer txStateMu.Unlock()
	out := make([]int, 0, len(runningTxns))
	for n := range runningTxns {
		out = append(out, n)
	}
	return out
}

// StartCheckpoint blocks new transactions from starting until EndCheckpoint.
func StartCheckpoint() {
	txStateMu.Lock()
	checkpointing = true
	txStateMu.Unlock()
}

// EndCheckpoint lets blocked transactions proceed.
func EndCheckpoint() {
	txStateMu.Lock()
	checkpointing = false
	checkpointCond.Broadcast()
	txStateMu.Unlock()
}

// Transaction provides ACID access to the database, coordinating concurrency
// control, buffer management, and recovery.
type Transaction struct {
	recoveryMgr RecoveryMgr
	concurMgr   *concurrency.ConcurrencyMgr
	bm          *buffer.Mgr
	fm          *file.FileMgr
	txnum       int
	myBuffers   *BufferList
}

// NewTransaction starts a transaction using the undo-only recovery manager.
func NewTransaction(fm *file.FileMgr, lm *log.LogMgr, bm *buffer.Mgr) (*Transaction, error) {
	return NewTransactionWithRecovery(fm, lm, bm, false)
}

// NewTransactionWithRecovery starts a transaction, optionally using the
// undo-redo recovery manager instead of the default undo-only manager.
func NewTransactionWithRecovery(fm *file.FileMgr, lm *log.LogMgr, bm *buffer.Mgr, useUndoRedo bool) (*Transaction, error) {
	txnum := beginTx()
	t := &Transaction{bm: bm, fm: fm, txnum: txnum}

	var rm RecoveryMgr
	var err error
	if useUndoRedo {
		rm, err = NewUndoRedoRecoveryMgr(t, txnum, lm, bm)
	} else {
		rm, err = NewUndoOnlyRecoveryMgr(t, txnum, lm, bm)
	}
	if err != nil {
		endTx(txnum)
		return nil, err
	}
	t.recoveryMgr = rm
	t.concurMgr = concurrency.NewConcurrencyMgr(txnum)
	t.myBuffers = NewBufferList(bm)
	return t, nil
}

// Commit flushes the log and buffers, releases locks, and unpins all buffers.
func (t *Transaction) Commit() error {
	if err := t.recoveryMgr.Commit(); err != nil {
		return err
	}
	if err := t.concurMgr.Release(); err != nil {
		return err
	}
	t.myBuffers.UnpinAll()
	endTx(t.txnum)
	Logf("transaction %d committed", t.txnum)
	return nil
}

// Rollback undoes all changes, releases locks, and unpins all buffers.
func (t *Transaction) Rollback() error {
	if err := t.recoveryMgr.Rollback(); err != nil {
		return err
	}
	if err := t.concurMgr.Release(); err != nil {
		return err
	}
	t.myBuffers.UnpinAll()
	endTx(t.txnum)
	Logf("transaction %d rolled back", t.txnum)
	return nil
}

// Recover flushes all buffers and undoes (and, for undo-redo, redoes) the log.
func (t *Transaction) Recover() error {
	if err := t.bm.FlushAll(t.txnum); err != nil {
		return err
	}
	return t.recoveryMgr.Recover()
}

// Pin pins the block, adding it to this transaction's buffer list.
func (t *Transaction) Pin(blk file.BlockID) error { return t.myBuffers.Pin(blk) }

// Unpin unpins the block from this transaction's buffer list.
func (t *Transaction) Unpin(blk file.BlockID) { t.myBuffers.Unpin(blk) }

// GetInt reads an integer after acquiring a shared lock.
func (t *Transaction) GetInt(blk file.BlockID, offset int) (int, error) {
	if err := t.concurMgr.SLock(blk); err != nil {
		return 0, err
	}
	return t.myBuffers.GetBuffer(blk).Contents().GetInt(offset), nil
}

// GetString reads a string after acquiring a shared lock.
func (t *Transaction) GetString(blk file.BlockID, offset int) (string, error) {
	if err := t.concurMgr.SLock(blk); err != nil {
		return "", err
	}
	return t.myBuffers.GetBuffer(blk).Contents().GetString(offset), nil
}

// SetInt writes an integer after acquiring an exclusive lock, optionally logging
// the old value for undo.
func (t *Transaction) SetInt(blk file.BlockID, offset, val int, okToLog bool) error {
	if err := t.concurMgr.XLock(blk); err != nil {
		return err
	}
	buff := t.myBuffers.GetBuffer(blk)
	lsn := -1
	if okToLog {
		var err error
		if lsn, err = t.recoveryMgr.SetInt(buff, offset, val); err != nil {
			return err
		}
	}
	if err := buff.Contents().SetInt(offset, val); err != nil {
		return err
	}
	buff.SetModified(t.txnum, lsn)
	return nil
}

// SetString writes a string after acquiring an exclusive lock, optionally logging
// the old value for undo.
func (t *Transaction) SetString(blk file.BlockID, offset int, val string, okToLog bool) error {
	if err := t.concurMgr.XLock(blk); err != nil {
		return err
	}
	buff := t.myBuffers.GetBuffer(blk)
	lsn := -1
	if okToLog {
		var err error
		if lsn, err = t.recoveryMgr.SetString(buff, offset, val); err != nil {
			return err
		}
	}
	if err := buff.Contents().SetString(offset, val); err != nil {
		return err
	}
	buff.SetModified(t.txnum, lsn)
	return nil
}

// Size returns the number of blocks in the file after a shared lock on the
// end-of-file sentinel block (to avoid phantoms).
func (t *Transaction) Size(filename string) (int, error) {
	dummy := file.NewBlockID(filename, endOfFile)
	if err := t.concurMgr.SLock(dummy); err != nil {
		return 0, err
	}
	return t.fm.Length(filename)
}

// Append appends a new block to the file after an exclusive lock on the
// end-of-file sentinel block.
func (t *Transaction) Append(filename string) (file.BlockID, error) {
	dummy := file.NewBlockID(filename, endOfFile)
	if err := t.concurMgr.XLock(dummy); err != nil {
		return file.BlockID{}, err
	}
	if _, err := t.recoveryMgr.Append(filename); err != nil {
		return file.BlockID{}, err
	}
	return t.fm.Append(filename)
}

// Truncate removes the last block from the file. Called only during rollback or
// crash recovery, so no lock is acquired here.
func (t *Transaction) Truncate(filename string) error { return t.fm.Truncate(filename) }

// BlockSize returns the underlying block size.
func (t *Transaction) BlockSize() int { return t.fm.BlockSize() }

// AvailableBuffs returns the number of unpinned buffers in the pool.
func (t *Transaction) AvailableBuffs() int { return t.bm.Available() }

// RunQuiescentCheckpointing blocks new transactions, waits for running ones to
// finish, flushes all dirty buffers, and writes a CHECKPOINT record.
func RunQuiescentCheckpointing(bm *buffer.Mgr, lm *log.LogMgr) error {
	StartCheckpoint()
	defer EndCheckpoint()
	for {
		txStateMu.Lock()
		empty := len(runningTxns) == 0
		txStateMu.Unlock()
		if empty {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if err := bm.FlushAllDirty(); err != nil {
		return err
	}
	lsn, err := WriteCheckpointRecord(lm)
	if err != nil {
		return err
	}
	return lm.Flush(lsn)
}
