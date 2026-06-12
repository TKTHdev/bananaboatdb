// Package buffer implements the buffer pool: a fixed set of in-memory frames
// (buffers) that cache disk blocks. Clients pin a block to keep it resident and
// unpin it when done; the manager evicts unpinned frames according to a
// pluggable replacement policy.
package buffer

import (
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

// Buffer is a single frame in the buffer pool. It wraps an in-memory page and
// tracks which disk block it holds, its pin count, and whether it is dirty.
type Buffer struct {
	fm       *file.FileMgr
	lm       *log.LogMgr
	contents *file.Page
	blk      *file.BlockID // nil when no block is assigned
	pins     int
	txnum    int
	lsn      int
}

// NewBuffer creates an empty buffer backed by a fresh page.
func NewBuffer(fm *file.FileMgr, lm *log.LogMgr) *Buffer {
	return &Buffer{
		fm:       fm,
		lm:       lm,
		contents: file.NewPage(fm.BlockSize()),
		txnum:    -1,
		lsn:      -1,
	}
}

// Contents returns the page held by this buffer.
func (b *Buffer) Contents() *file.Page { return b.contents }

// Block returns the block currently assigned to this buffer, or nil if none.
func (b *Buffer) Block() *file.BlockID { return b.blk }

// SetModified marks this buffer as modified by the given transaction. A
// non-negative LSN is recorded so the log can be flushed before write-back.
func (b *Buffer) SetModified(txNum, lsn int) {
	b.txnum = txNum
	if lsn >= 0 {
		b.lsn = lsn
	}
}

// ModifyingTxn returns the transaction that last modified this buffer, or -1 if
// the buffer is clean.
func (b *Buffer) ModifyingTxn() int { return b.txnum }

// AssignToBlock flushes any dirty contents, then loads the given block from disk
// and resets the pin count.
func (b *Buffer) AssignToBlock(blk file.BlockID) error {
	if err := b.Flush(); err != nil {
		return err
	}
	b.blk = &blk
	if err := b.fm.Read(blk, b.contents); err != nil {
		return err
	}
	b.pins = 0
	return nil
}

// Flush writes the buffer back to disk if it is dirty, flushing the log up to the
// recorded LSN first, then marks the buffer clean.
func (b *Buffer) Flush() error {
	if b.txnum >= 0 {
		if err := b.lm.Flush(b.lsn); err != nil {
			return err
		}
		if err := b.fm.Write(*b.blk, b.contents); err != nil {
			return err
		}
		b.txnum = -1
	}
	return nil
}

// Pin increments the pin count.
func (b *Buffer) Pin() { b.pins++ }

// Unpin decrements the pin count.
func (b *Buffer) Unpin() { b.pins-- }

// IsPinned reports whether this buffer is pinned by at least one client.
func (b *Buffer) IsPinned() bool { return b.pins > 0 }

// GetLSN returns the LSN of the most recent modification log record.
func (b *Buffer) GetLSN() int { return b.lsn }
