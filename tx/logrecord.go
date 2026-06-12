package tx

import (
	"fmt"
	"strings"

	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

// Log record operation types.
const (
	OpCheckpoint   = 0
	OpStart        = 1
	OpCommit       = 2
	OpRollback     = 3
	OpSetInt       = 4
	OpSetString    = 5
	OpNQCheckpoint = 6
	OpAppend       = 7
)

// LogRecord is a single write-ahead-log record. Each record knows its operation
// type and transaction, and can undo (and, where applicable, redo) its effect.
type LogRecord interface {
	Op() int
	TxNumber() int
	Undo(tx *Transaction) error
	Redo(tx *Transaction) error
}

// CreateLogRecord deserializes raw log bytes into the appropriate record type,
// or returns nil for an unrecognized operation.
func CreateLogRecord(bytes []byte) LogRecord {
	p := file.NewPageFromBytes(bytes)
	switch p.GetInt(0) {
	case OpCheckpoint:
		return &CheckpointRecord{}
	case OpStart:
		return newStartRecord(p)
	case OpCommit:
		return newCommitRecord(p)
	case OpRollback:
		return newRollbackRecord(p)
	case OpSetInt:
		return newSetIntRecord(p)
	case OpSetString:
		return newSetStringRecord(p)
	case OpNQCheckpoint:
		return newNQCheckpointRecord(p)
	case OpAppend:
		return newAppendRecord(p)
	default:
		return nil
	}
}

// --- CHECKPOINT ---

// CheckpointRecord marks a quiescent checkpoint. It has no transaction and
// cannot be undone or redone.
type CheckpointRecord struct{}

func (r *CheckpointRecord) Op() int                 { return OpCheckpoint }
func (r *CheckpointRecord) TxNumber() int           { return -1 }
func (r *CheckpointRecord) Undo(*Transaction) error { return nil }
func (r *CheckpointRecord) Redo(*Transaction) error { return nil }
func (r *CheckpointRecord) String() string          { return "<CHECKPOINT>" }

// WriteCheckpointRecord appends a CHECKPOINT record and returns its LSN.
func WriteCheckpointRecord(lm *log.LogMgr) (int, error) {
	rec := make([]byte, 4)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpCheckpoint)
	return lm.Append(rec)
}

// --- START ---

// StartRecord marks the start of a transaction.
type StartRecord struct{ txnum int }

func newStartRecord(p *file.Page) *StartRecord { return &StartRecord{txnum: p.GetInt(4)} }
func (r *StartRecord) Op() int                 { return OpStart }
func (r *StartRecord) TxNumber() int           { return r.txnum }
func (r *StartRecord) Undo(*Transaction) error { return nil }
func (r *StartRecord) Redo(*Transaction) error { return nil }
func (r *StartRecord) String() string          { return fmt.Sprintf("<START %d>", r.txnum) }

// WriteStartRecord appends a START record for the transaction.
func WriteStartRecord(lm *log.LogMgr, txnum int) (int, error) {
	rec := make([]byte, 2*4)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpStart)
	_ = p.SetInt(4, txnum)
	return lm.Append(rec)
}

// --- COMMIT ---

// CommitRecord marks a transaction commit.
type CommitRecord struct{ txnum int }

func newCommitRecord(p *file.Page) *CommitRecord { return &CommitRecord{txnum: p.GetInt(4)} }
func (r *CommitRecord) Op() int                  { return OpCommit }
func (r *CommitRecord) TxNumber() int            { return r.txnum }
func (r *CommitRecord) Undo(*Transaction) error  { return nil }
func (r *CommitRecord) Redo(*Transaction) error  { return nil }
func (r *CommitRecord) String() string           { return fmt.Sprintf("<COMMIT %d>", r.txnum) }

// WriteCommitRecord appends a COMMIT record for the transaction.
func WriteCommitRecord(lm *log.LogMgr, txnum int) (int, error) {
	rec := make([]byte, 2*4)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpCommit)
	_ = p.SetInt(4, txnum)
	return lm.Append(rec)
}

// --- ROLLBACK ---

// RollbackRecord marks a transaction rollback.
type RollbackRecord struct{ txnum int }

func newRollbackRecord(p *file.Page) *RollbackRecord { return &RollbackRecord{txnum: p.GetInt(4)} }
func (r *RollbackRecord) Op() int                    { return OpRollback }
func (r *RollbackRecord) TxNumber() int              { return r.txnum }
func (r *RollbackRecord) Undo(*Transaction) error    { return nil }
func (r *RollbackRecord) Redo(*Transaction) error    { return nil }
func (r *RollbackRecord) String() string             { return fmt.Sprintf("<ROLLBACK %d>", r.txnum) }

// WriteRollbackRecord appends a ROLLBACK record for the transaction.
func WriteRollbackRecord(lm *log.LogMgr, txnum int) (int, error) {
	rec := make([]byte, 2*4)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpRollback)
	_ = p.SetInt(4, txnum)
	return lm.Append(rec)
}

// --- SETINT ---

// SetIntRecord captures an integer update with its old and new values.
// Layout: [SETINT][txnum][filename][blocknum][offset][oldval][newval]
type SetIntRecord struct {
	txnum, offset  int
	oldval, newval int
	blk            file.BlockID
}

func newSetIntRecord(p *file.Page) *SetIntRecord {
	tpos := 4
	txnum := p.GetInt(tpos)
	fpos := tpos + 4
	filename := p.GetString(fpos)
	bpos := fpos + file.MaxLength(len(filename))
	blknum := p.GetInt(bpos)
	opos := bpos + 4
	offset := p.GetInt(opos)
	ovpos := opos + 4
	oldval := p.GetInt(ovpos)
	nvpos := ovpos + 4
	newval := p.GetInt(nvpos)
	return &SetIntRecord{txnum: txnum, offset: offset, oldval: oldval, newval: newval, blk: file.NewBlockID(filename, blknum)}
}

func (r *SetIntRecord) Op() int       { return OpSetInt }
func (r *SetIntRecord) TxNumber() int { return r.txnum }
func (r *SetIntRecord) String() string {
	return fmt.Sprintf("<SETINT %d %v %d %d %d>", r.txnum, r.blk, r.offset, r.oldval, r.newval)
}

// Undo restores the old value (the undo itself is not logged).
func (r *SetIntRecord) Undo(tx *Transaction) error {
	if err := tx.Pin(r.blk); err != nil {
		return err
	}
	if err := tx.SetInt(r.blk, r.offset, r.oldval, false); err != nil {
		return err
	}
	tx.Unpin(r.blk)
	return nil
}

// Redo re-applies the new value (the redo itself is not logged).
func (r *SetIntRecord) Redo(tx *Transaction) error {
	if err := tx.Pin(r.blk); err != nil {
		return err
	}
	if err := tx.SetInt(r.blk, r.offset, r.newval, false); err != nil {
		return err
	}
	tx.Unpin(r.blk)
	return nil
}

// WriteSetIntRecord appends a SETINT record capturing old and new values.
func WriteSetIntRecord(lm *log.LogMgr, txnum int, blk file.BlockID, offset, oldval, newval int) (int, error) {
	tpos := 4
	fpos := tpos + 4
	bpos := fpos + file.MaxLength(len(blk.FileName()))
	opos := bpos + 4
	ovpos := opos + 4
	nvpos := ovpos + 4
	reclen := nvpos + 4
	rec := make([]byte, reclen)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpSetInt)
	_ = p.SetInt(tpos, txnum)
	_ = p.SetString(fpos, blk.FileName())
	_ = p.SetInt(bpos, blk.Number())
	_ = p.SetInt(opos, offset)
	_ = p.SetInt(ovpos, oldval)
	_ = p.SetInt(nvpos, newval)
	return lm.Append(rec)
}

// --- SETSTRING ---

// SetStringRecord captures a string update with its old and new values.
// Layout: [SETSTRING][txnum][filename][blocknum][offset][oldval][newval]
type SetStringRecord struct {
	txnum, offset  int
	oldval, newval string
	blk            file.BlockID
}

func newSetStringRecord(p *file.Page) *SetStringRecord {
	tpos := 4
	txnum := p.GetInt(tpos)
	fpos := tpos + 4
	filename := p.GetString(fpos)
	bpos := fpos + file.MaxLength(len(filename))
	blknum := p.GetInt(bpos)
	opos := bpos + 4
	offset := p.GetInt(opos)
	vpos := opos + 4
	oldval := p.GetString(vpos)
	nvpos := vpos + file.MaxLength(len(oldval))
	newval := p.GetString(nvpos)
	return &SetStringRecord{txnum: txnum, offset: offset, oldval: oldval, newval: newval, blk: file.NewBlockID(filename, blknum)}
}

func (r *SetStringRecord) Op() int       { return OpSetString }
func (r *SetStringRecord) TxNumber() int { return r.txnum }
func (r *SetStringRecord) String() string {
	return fmt.Sprintf("<SETSTRING %d %v %d %s %s>", r.txnum, r.blk, r.offset, r.oldval, r.newval)
}

// Undo restores the old value (the undo itself is not logged).
func (r *SetStringRecord) Undo(tx *Transaction) error {
	if err := tx.Pin(r.blk); err != nil {
		return err
	}
	if err := tx.SetString(r.blk, r.offset, r.oldval, false); err != nil {
		return err
	}
	tx.Unpin(r.blk)
	return nil
}

// Redo re-applies the new value (the redo itself is not logged).
func (r *SetStringRecord) Redo(tx *Transaction) error {
	if err := tx.Pin(r.blk); err != nil {
		return err
	}
	if err := tx.SetString(r.blk, r.offset, r.newval, false); err != nil {
		return err
	}
	tx.Unpin(r.blk)
	return nil
}

// WriteSetStringRecord appends a SETSTRING record capturing old and new values.
func WriteSetStringRecord(lm *log.LogMgr, txnum int, blk file.BlockID, offset int, oldval, newval string) (int, error) {
	tpos := 4
	fpos := tpos + 4
	bpos := fpos + file.MaxLength(len(blk.FileName()))
	opos := bpos + 4
	ovpos := opos + 4
	nvpos := ovpos + file.MaxLength(len(oldval))
	reclen := nvpos + file.MaxLength(len(newval))
	rec := make([]byte, reclen)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpSetString)
	_ = p.SetInt(tpos, txnum)
	_ = p.SetString(fpos, blk.FileName())
	_ = p.SetInt(bpos, blk.Number())
	_ = p.SetInt(opos, offset)
	_ = p.SetString(ovpos, oldval)
	_ = p.SetString(nvpos, newval)
	return lm.Append(rec)
}

// --- NQCHECKPOINT ---

// NQCheckpointRecord marks a non-quiescent checkpoint and records the set of
// transactions active at checkpoint time.
// Layout: [NQCHECKPOINT][count][txnum1][txnum2]...
type NQCheckpointRecord struct{ txnums []int }

func newNQCheckpointRecord(p *file.Page) *NQCheckpointRecord {
	tpos := 4
	count := p.GetInt(tpos)
	txnums := make([]int, 0, count)
	pos := tpos + 4
	for i := 0; i < count; i++ {
		txnums = append(txnums, p.GetInt(pos))
		pos += 4
	}
	return &NQCheckpointRecord{txnums: txnums}
}

func (r *NQCheckpointRecord) Op() int                 { return OpNQCheckpoint }
func (r *NQCheckpointRecord) TxNumber() int           { return -1 }
func (r *NQCheckpointRecord) Undo(*Transaction) error { return nil }
func (r *NQCheckpointRecord) Redo(*Transaction) error { return nil }

// ActiveTxns returns the transactions active at checkpoint time.
func (r *NQCheckpointRecord) ActiveTxns() []int { return r.txnums }

func (r *NQCheckpointRecord) String() string {
	parts := make([]string, len(r.txnums))
	for i, n := range r.txnums {
		parts[i] = fmt.Sprintf("%d", n)
	}
	return "<NQCHECKPOINT " + strings.Join(parts, ",") + ">"
}

// WriteNQCheckpointRecord appends a NQCHECKPOINT record with the active txn list.
func WriteNQCheckpointRecord(lm *log.LogMgr, txnums []int) (int, error) {
	reclen := 4 + 4 + len(txnums)*4
	rec := make([]byte, reclen)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpNQCheckpoint)
	_ = p.SetInt(4, len(txnums))
	pos := 2 * 4
	for _, txnum := range txnums {
		_ = p.SetInt(pos, txnum)
		pos += 4
	}
	return lm.Append(rec)
}

// --- APPEND ---

// AppendRecord captures a block-append so it can be undone (by truncation).
// Layout: [APPEND][txnum][filename]
type AppendRecord struct {
	txnum    int
	filename string
}

func newAppendRecord(p *file.Page) *AppendRecord {
	tpos := 4
	txnum := p.GetInt(tpos)
	fpos := tpos + 4
	return &AppendRecord{txnum: txnum, filename: p.GetString(fpos)}
}

func (r *AppendRecord) Op() int       { return OpAppend }
func (r *AppendRecord) TxNumber() int { return r.txnum }
func (r *AppendRecord) String() string {
	return fmt.Sprintf("<APPEND %d %s>", r.txnum, r.filename)
}

// Undo truncates the last block from the file.
func (r *AppendRecord) Undo(tx *Transaction) error { return tx.Truncate(r.filename) }

// Redo is a no-op: appends are written directly to disk by FileMgr.Append.
func (r *AppendRecord) Redo(*Transaction) error { return nil }

// WriteAppendRecord appends an APPEND record.
func WriteAppendRecord(lm *log.LogMgr, txnum int, filename string) (int, error) {
	tpos := 4
	fpos := tpos + 4
	reclen := fpos + file.MaxLength(len(filename))
	rec := make([]byte, reclen)
	p := file.NewPageFromBytes(rec)
	_ = p.SetInt(0, OpAppend)
	_ = p.SetInt(tpos, txnum)
	_ = p.SetString(fpos, filename)
	return lm.Append(rec)
}
