// Package tx implements transactions together with the recovery manager, log
// records, and checkpoint strategies. These are grouped into one package because
// recovery's log records call back into Transaction (to undo/redo), while
// Transaction holds a recovery manager — a mutual dependency Go forbids across
// package boundaries.
package tx

import (
	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
)

// BufferList tracks the buffers a single transaction has pinned and supports a
// bulk unpin when the transaction ends.
type BufferList struct {
	bm      *buffer.Mgr
	buffers map[file.BlockID]*buffer.Buffer
	pins    []file.BlockID
}

// NewBufferList creates a buffer list backed by the given buffer manager.
func NewBufferList(bm *buffer.Mgr) *BufferList {
	return &BufferList{
		bm:      bm,
		buffers: make(map[file.BlockID]*buffer.Buffer),
	}
}

// GetBuffer returns the buffer currently assigned to the block, or nil.
func (bl *BufferList) GetBuffer(blk file.BlockID) *buffer.Buffer {
	return bl.buffers[blk]
}

// Pin pins the block via the buffer manager and records it.
func (bl *BufferList) Pin(blk file.BlockID) error {
	buff, err := bl.bm.Pin(blk)
	if err != nil {
		return err
	}
	bl.buffers[blk] = buff
	bl.pins = append(bl.pins, blk)
	return nil
}

// Unpin unpins one reference to the block, removing the mapping when the last
// reference is gone.
func (bl *BufferList) Unpin(blk file.BlockID) {
	buff, ok := bl.buffers[blk]
	if !ok {
		return
	}
	bl.bm.Unpin(buff)
	bl.removeFirstPin(blk)
	if !bl.containsPin(blk) {
		delete(bl.buffers, blk)
	}
}

// UnpinAll unpins every buffer held by the transaction and clears the list.
func (bl *BufferList) UnpinAll() {
	for _, blk := range bl.pins {
		bl.bm.Unpin(bl.buffers[blk])
	}
	bl.buffers = make(map[file.BlockID]*buffer.Buffer)
	bl.pins = nil
}

func (bl *BufferList) removeFirstPin(blk file.BlockID) {
	for i, b := range bl.pins {
		if b == blk {
			bl.pins = append(bl.pins[:i], bl.pins[i+1:]...)
			return
		}
	}
}

func (bl *BufferList) containsPin(blk file.BlockID) bool {
	for _, b := range bl.pins {
		if b == blk {
			return true
		}
	}
	return false
}
