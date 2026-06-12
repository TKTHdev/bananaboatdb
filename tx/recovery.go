package tx

import (
	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/log"
)

// RecoveryMgr is a per-transaction recovery manager. It writes the appropriate
// log records on updates and drives commit, rollback, and crash recovery.
type RecoveryMgr interface {
	Commit() error
	Rollback() error
	Recover() error
	SetInt(buff *buffer.Buffer, offset, newval int) (int, error)
	SetString(buff *buffer.Buffer, offset int, newval string) (int, error)
	Append(filename string) (int, error)
}

// eachBackward iterates the log newest-first, invoking fn for each record. fn
// returns stop=true to end iteration early.
func eachBackward(lm *log.LogMgr, fn func(bytes []byte, rec LogRecord) (stop bool, err error)) error {
	it, err := lm.Backward()
	if err != nil {
		return err
	}
	for {
		bytes, ok := it.Next()
		if !ok {
			break
		}
		stop, err := fn(bytes, CreateLogRecord(bytes))
		if err != nil {
			return err
		}
		if stop {
			return nil
		}
	}
	return it.Err()
}

func contains(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// --- Undo-only (force policy) ---

// UndoOnlyRecoveryMgr flushes all dirty buffers at commit (force policy), so
// recovery only needs an undo pass.
type UndoOnlyRecoveryMgr struct {
	lm    *log.LogMgr
	bm    *buffer.Mgr
	tx    *Transaction
	txnum int
}

// NewUndoOnlyRecoveryMgr creates the manager and writes a START record.
func NewUndoOnlyRecoveryMgr(tx *Transaction, txnum int, lm *log.LogMgr, bm *buffer.Mgr) (*UndoOnlyRecoveryMgr, error) {
	if _, err := WriteStartRecord(lm, txnum); err != nil {
		return nil, err
	}
	return &UndoOnlyRecoveryMgr{lm: lm, bm: bm, tx: tx, txnum: txnum}, nil
}

func (m *UndoOnlyRecoveryMgr) Commit() error {
	if err := m.bm.FlushAll(m.txnum); err != nil {
		return err
	}
	lsn, err := WriteCommitRecord(m.lm, m.txnum)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoOnlyRecoveryMgr) Rollback() error {
	if err := m.doRollback(); err != nil {
		return err
	}
	if err := m.bm.FlushAll(m.txnum); err != nil {
		return err
	}
	lsn, err := WriteRollbackRecord(m.lm, m.txnum)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoOnlyRecoveryMgr) Recover() error {
	if err := m.doRecover(); err != nil {
		return err
	}
	if err := m.bm.FlushAll(m.txnum); err != nil {
		return err
	}
	lsn, err := WriteCheckpointRecord(m.lm)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoOnlyRecoveryMgr) SetInt(buff *buffer.Buffer, offset, newval int) (int, error) {
	oldval := buff.Contents().GetInt(offset)
	return WriteSetIntRecord(m.lm, m.txnum, *buff.Block(), offset, oldval, newval)
}

func (m *UndoOnlyRecoveryMgr) SetString(buff *buffer.Buffer, offset int, newval string) (int, error) {
	oldval := buff.Contents().GetString(offset)
	return WriteSetStringRecord(m.lm, m.txnum, *buff.Block(), offset, oldval, newval)
}

func (m *UndoOnlyRecoveryMgr) Append(filename string) (int, error) {
	return WriteAppendRecord(m.lm, m.txnum, filename)
}

func (m *UndoOnlyRecoveryMgr) doRollback() error {
	return eachBackward(m.lm, func(_ []byte, rec LogRecord) (bool, error) {
		if rec.TxNumber() == m.txnum {
			if rec.Op() == OpStart {
				return true, nil
			}
			if err := rec.Undo(m.tx); err != nil {
				return false, err
			}
		}
		return false, nil
	})
}

func (m *UndoOnlyRecoveryMgr) doRecover() error {
	var finishedTxs []int
	// After a non-quiescent checkpoint, the set of txns that were active then and
	// have not yet finished; we keep scanning until all their STARTs are found.
	var unresolved map[int]bool

	return eachBackward(m.lm, func(_ []byte, rec LogRecord) (bool, error) {
		switch rec.Op() {
		case OpCheckpoint:
			return true, nil
		case OpNQCheckpoint:
			unresolved = map[int]bool{}
			for _, txnum := range rec.(*NQCheckpointRecord).ActiveTxns() {
				if !contains(finishedTxs, txnum) {
					unresolved[txnum] = true
				}
			}
			if len(unresolved) == 0 {
				return true, nil
			}
			return false, nil
		case OpCommit, OpRollback:
			finishedTxs = append(finishedTxs, rec.TxNumber())
			delete(unresolved, rec.TxNumber())
			return false, nil
		}

		if unresolved != nil {
			if unresolved[rec.TxNumber()] {
				if rec.Op() == OpStart {
					delete(unresolved, rec.TxNumber())
					if len(unresolved) == 0 {
						return true, nil
					}
				} else if err := rec.Undo(m.tx); err != nil {
					return false, err
				}
			}
			return false, nil
		}

		if !contains(finishedTxs, rec.TxNumber()) {
			if err := rec.Undo(m.tx); err != nil {
				return false, err
			}
		}
		return false, nil
	})
}

// --- Undo-redo (no-force policy) ---

// UndoRedoRecoveryMgr does not force buffers at commit; recovery runs an undo
// pass followed by a redo pass. Log records store both old and new values.
type UndoRedoRecoveryMgr struct {
	lm    *log.LogMgr
	bm    *buffer.Mgr
	tx    *Transaction
	txnum int
}

// NewUndoRedoRecoveryMgr creates the manager and writes a START record.
func NewUndoRedoRecoveryMgr(tx *Transaction, txnum int, lm *log.LogMgr, bm *buffer.Mgr) (*UndoRedoRecoveryMgr, error) {
	if _, err := WriteStartRecord(lm, txnum); err != nil {
		return nil, err
	}
	return &UndoRedoRecoveryMgr{lm: lm, bm: bm, tx: tx, txnum: txnum}, nil
}

func (m *UndoRedoRecoveryMgr) Commit() error {
	// No-force: modified buffers are not flushed at commit.
	lsn, err := WriteCommitRecord(m.lm, m.txnum)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoRedoRecoveryMgr) Rollback() error {
	if err := m.doRollback(); err != nil {
		return err
	}
	lsn, err := WriteRollbackRecord(m.lm, m.txnum)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoRedoRecoveryMgr) Recover() error {
	if err := m.doRecover(); err != nil {
		return err
	}
	if err := m.bm.FlushAll(m.txnum); err != nil {
		return err
	}
	lsn, err := WriteCheckpointRecord(m.lm)
	if err != nil {
		return err
	}
	return m.lm.Flush(lsn)
}

func (m *UndoRedoRecoveryMgr) SetInt(buff *buffer.Buffer, offset, newval int) (int, error) {
	oldval := buff.Contents().GetInt(offset)
	return WriteSetIntRecord(m.lm, m.txnum, *buff.Block(), offset, oldval, newval)
}

func (m *UndoRedoRecoveryMgr) SetString(buff *buffer.Buffer, offset int, newval string) (int, error) {
	oldval := buff.Contents().GetString(offset)
	return WriteSetStringRecord(m.lm, m.txnum, *buff.Block(), offset, oldval, newval)
}

func (m *UndoRedoRecoveryMgr) Append(filename string) (int, error) {
	return WriteAppendRecord(m.lm, m.txnum, filename)
}

func (m *UndoRedoRecoveryMgr) doRollback() error {
	return eachBackward(m.lm, func(_ []byte, rec LogRecord) (bool, error) {
		if rec.TxNumber() == m.txnum {
			if rec.Op() == OpStart {
				return true, nil
			}
			if err := rec.Undo(m.tx); err != nil {
				return false, err
			}
		}
		return false, nil
	})
}

func (m *UndoRedoRecoveryMgr) doRecover() error {
	var committedTxns, rolledBackTxns []int
	var recordsToRedo [][]byte
	var unresolved map[int]bool

	// Phase 1: backward scan (undo pass) collecting records for redo.
	err := eachBackward(m.lm, func(bytes []byte, rec LogRecord) (bool, error) {
		switch rec.Op() {
		case OpCheckpoint:
			return true, nil
		case OpNQCheckpoint:
			unresolved = map[int]bool{}
			for _, txnum := range rec.(*NQCheckpointRecord).ActiveTxns() {
				if !contains(committedTxns, txnum) && !contains(rolledBackTxns, txnum) {
					unresolved[txnum] = true
				}
			}
			if len(unresolved) == 0 {
				return true, nil
			}
			return false, nil
		case OpCommit:
			committedTxns = append(committedTxns, rec.TxNumber())
			delete(unresolved, rec.TxNumber())
			return false, nil
		case OpRollback:
			rolledBackTxns = append(rolledBackTxns, rec.TxNumber())
			delete(unresolved, rec.TxNumber())
			return false, nil
		}

		if unresolved != nil {
			if unresolved[rec.TxNumber()] {
				if rec.Op() == OpStart {
					delete(unresolved, rec.TxNumber())
					if len(unresolved) == 0 {
						return true, nil
					}
				} else {
					recordsToRedo = append(recordsToRedo, bytes)
					if !contains(committedTxns, rec.TxNumber()) {
						if err := rec.Undo(m.tx); err != nil {
							return false, err
						}
					}
				}
			}
			return false, nil
		}

		recordsToRedo = append(recordsToRedo, bytes)
		if !contains(committedTxns, rec.TxNumber()) && !contains(rolledBackTxns, rec.TxNumber()) {
			if err := rec.Undo(m.tx); err != nil {
				return false, err
			}
		}
		return false, nil
	})
	if err != nil {
		return err
	}

	// Phase 2: forward scan (redo pass) over committed transactions.
	for i := len(recordsToRedo) - 1; i >= 0; i-- {
		rec := CreateLogRecord(recordsToRedo[i])
		if contains(committedTxns, rec.TxNumber()) {
			if err := rec.Redo(m.tx); err != nil {
				return err
			}
		}
	}
	return nil
}

// compile-time interface checks
var (
	_ RecoveryMgr = (*UndoOnlyRecoveryMgr)(nil)
	_ RecoveryMgr = (*UndoRedoRecoveryMgr)(nil)
)
