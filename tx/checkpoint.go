package tx

import (
	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/log"
)

// CheckpointStrategy performs a database checkpoint.
type CheckpointStrategy interface {
	RunCheckpoint(bm *buffer.Mgr, lm *log.LogMgr) error
}

// QuiescentCheckpointStrategy blocks new transactions, waits for running ones to
// finish, then flushes all dirty buffers and writes a CHECKPOINT record.
type QuiescentCheckpointStrategy struct{}

// RunCheckpoint performs a quiescent checkpoint.
func (QuiescentCheckpointStrategy) RunCheckpoint(bm *buffer.Mgr, lm *log.LogMgr) error {
	return RunQuiescentCheckpointing(bm, lm)
}

// NonQuiescentCheckpointStrategy snapshots the active transactions, writes a
// NQCHECKPOINT record, and flushes all dirty buffers without blocking.
type NonQuiescentCheckpointStrategy struct{}

// RunCheckpoint performs a non-quiescent checkpoint.
func (NonQuiescentCheckpointStrategy) RunCheckpoint(bm *buffer.Mgr, lm *log.LogMgr) error {
	active := RunningTxns()
	lsn, err := WriteNQCheckpointRecord(lm, active)
	if err != nil {
		return err
	}
	if err := lm.Flush(lsn); err != nil {
		return err
	}
	return bm.FlushAllDirty()
}

var (
	_ CheckpointStrategy = QuiescentCheckpointStrategy{}
	_ CheckpointStrategy = NonQuiescentCheckpointStrategy{}
)
