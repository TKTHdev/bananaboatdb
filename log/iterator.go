package log

import "github.com/TKTHdev/bananaboatdb/file"

// Iterator yields raw log records one at a time. Next returns the next record
// and true, or nil and false when iteration is exhausted (or an error occurred,
// which is then reported by Err).
type Iterator interface {
	Next() ([]byte, bool)
	Err() error
}

// BackwardLogIterator iterates over log records in reverse chronological order,
// starting from the most recent block and moving backward through earlier blocks.
type BackwardLogIterator struct {
	fm         *file.FileMgr
	blk        file.BlockID
	p          *file.Page
	currentPos int
	err        error
}

func newBackwardLogIterator(fm *file.FileMgr, blk file.BlockID) (*BackwardLogIterator, error) {
	it := &BackwardLogIterator{
		fm:  fm,
		blk: blk,
		p:   file.NewPage(fm.BlockSize()),
	}
	if err := it.moveToBlock(blk); err != nil {
		return nil, err
	}
	return it, nil
}

func (it *BackwardLogIterator) moveToBlock(blk file.BlockID) error {
	if err := it.fm.Read(blk, it.p); err != nil {
		return err
	}
	it.currentPos = it.p.GetInt(0) // boundary
	return nil
}

// Next returns the next (earlier) log record, or nil/false when exhausted.
func (it *BackwardLogIterator) Next() ([]byte, bool) {
	if it.err != nil {
		return nil, false
	}
	blockSize := it.fm.BlockSize()
	if it.currentPos >= blockSize && it.blk.Number() <= 0 {
		return nil, false
	}
	if it.currentPos >= blockSize {
		it.blk = file.NewBlockID(it.blk.FileName(), it.blk.Number()-1)
		if err := it.moveToBlock(it.blk); err != nil {
			it.err = err
			return nil, false
		}
	}
	// Each record is stored as [length(int)][record bytes].
	rec := it.p.GetBytes(it.currentPos)
	it.currentPos += 4 + len(rec)
	return rec, true
}

// Err returns the first error encountered during iteration, if any.
func (it *BackwardLogIterator) Err() error { return it.err }

// ForwardLogIterator iterates over log records in chronological order, starting
// from block 0 and moving forward. Within each block, records are yielded from
// oldest to newest.
type ForwardLogIterator struct {
	fm            *file.FileMgr
	lastblk       file.BlockID
	p             *file.Page
	currentBlkNum int
	positions     []int
	posIndex      int
	err           error
}

func newForwardLogIterator(fm *file.FileMgr, lastblk file.BlockID) (*ForwardLogIterator, error) {
	it := &ForwardLogIterator{
		fm:      fm,
		lastblk: lastblk,
		p:       file.NewPage(fm.BlockSize()),
	}
	if err := it.moveToBlock(0); err != nil {
		return nil, err
	}
	return it, nil
}

func (it *ForwardLogIterator) moveToBlock(blknum int) error {
	blk := file.NewBlockID(it.lastblk.FileName(), blknum)
	if err := it.fm.Read(blk, it.p); err != nil {
		return err
	}
	boundary := it.p.GetInt(0)
	// Records are stored from boundary toward the end of the block, each as
	// [length(int)][record bytes].
	it.positions = it.positions[:0]
	pos := boundary
	for pos < it.fm.BlockSize() {
		it.positions = append(it.positions, pos)
		rec := it.p.GetBytes(pos)
		pos += 4 + len(rec)
	}
	it.posIndex = 0
	it.currentBlkNum = blknum
	return nil
}

// Next returns the next (later) log record, or nil/false when exhausted.
func (it *ForwardLogIterator) Next() ([]byte, bool) {
	if it.err != nil {
		return nil, false
	}
	for it.posIndex >= len(it.positions) {
		if it.currentBlkNum >= it.lastblk.Number() {
			return nil, false
		}
		if err := it.moveToBlock(it.currentBlkNum + 1); err != nil {
			it.err = err
			return nil, false
		}
	}
	rec := it.p.GetBytes(it.positions[it.posIndex])
	it.posIndex++
	return rec, true
}

// Err returns the first error encountered during iteration, if any.
func (it *ForwardLogIterator) Err() error { return it.err }
