package buffer

import (
	"math"

	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

// indexOf returns the position of buff within pool, or -1 if absent.
func indexOf(pool []*Buffer, buff *Buffer) int {
	for i, b := range pool {
		if b == buff {
			return i
		}
	}
	return -1
}

// --- Naive: first unpinned buffer ---

type naivePolicy struct{ basePolicy }

func (p *naivePolicy) chooseUnpinned() *Buffer {
	for _, buff := range p.pool {
		if !buff.IsPinned() {
			return buff
		}
	}
	return nil
}

// NewBufferMgr creates a buffer manager using the naive replacement strategy.
func NewBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &naivePolicy{basePolicy{pool}}
	})
}

// --- FIFO: evict the buffer whose block was loaded earliest ---

type fifoPolicy struct {
	basePolicy
	seqReadIn []int64
	seq       int64
}

func (p *fifoPolicy) onReplaced(buff *Buffer, _ file.BlockID) {
	if idx := indexOf(p.pool, buff); idx >= 0 {
		p.seq++
		p.seqReadIn[idx] = p.seq
	}
}

func (p *fifoPolicy) chooseUnpinned() *Buffer {
	// Prefer truly free frames first.
	for _, buff := range p.pool {
		if !buff.IsPinned() && buff.Block() == nil {
			return buff
		}
	}
	// Otherwise pick the oldest loaded unpinned frame.
	candidate := -1
	oldest := int64(math.MaxInt64)
	for i, buff := range p.pool {
		if !buff.IsPinned() && p.seqReadIn[i] < oldest {
			oldest = p.seqReadIn[i]
			candidate = i
		}
	}
	if candidate >= 0 {
		return p.pool[candidate]
	}
	return nil
}

// NewFIFOBufferMgr creates a buffer manager using FIFO replacement.
func NewFIFOBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &fifoPolicy{basePolicy: basePolicy{pool}, seqReadIn: make([]int64, numbuffs)}
	})
}

// --- LRU: evict the unpinned buffer that was unpinned longest ago ---

type lruPolicy struct {
	basePolicy
	seqUnpinned []int64
	seq         int64
}

func (p *lruPolicy) onUnpinned(buff *Buffer) {
	if idx := indexOf(p.pool, buff); idx >= 0 {
		p.seq++
		p.seqUnpinned[idx] = p.seq
	}
}

func (p *lruPolicy) chooseUnpinned() *Buffer {
	for _, buff := range p.pool {
		if !buff.IsPinned() && buff.Block() == nil {
			return buff
		}
	}
	candidate := -1
	oldest := int64(math.MaxInt64)
	for i, buff := range p.pool {
		if !buff.IsPinned() && p.seqUnpinned[i] < oldest {
			oldest = p.seqUnpinned[i]
			candidate = i
		}
	}
	if candidate >= 0 {
		return p.pool[candidate]
	}
	return nil
}

// NewLRUBufferMgr creates a buffer manager using LRU replacement.
func NewLRUBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &lruPolicy{basePolicy: basePolicy{pool}, seqUnpinned: make([]int64, numbuffs)}
	})
}

// --- Clock (second-chance): round-robin sweep ---

type clockPolicy struct {
	basePolicy
	clock int
}

func (p *clockPolicy) chooseUnpinned() *Buffer {
	n := len(p.pool)
	for offset := 0; offset < n; offset++ {
		idx := (p.clock + offset) % n
		if !p.pool[idx].IsPinned() {
			p.clock = (idx + 1) % n
			return p.pool[idx]
		}
	}
	return nil
}

// NewClockBufferMgr creates a buffer manager using clock replacement.
func NewClockBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &clockPolicy{basePolicy: basePolicy{pool}}
	})
}

// --- Clean-first: prefer evicting clean (unmodified) pages ---

type cleanFirstPolicy struct{ basePolicy }

func (p *cleanFirstPolicy) chooseUnpinned() *Buffer {
	for _, buff := range p.pool {
		if !buff.IsPinned() && buff.ModifyingTxn() == -1 {
			return buff
		}
	}
	for _, buff := range p.pool {
		if !buff.IsPinned() {
			return buff
		}
	}
	return nil
}

// NewCleanFirstBufferMgr creates a buffer manager that evicts clean pages first.
func NewCleanFirstBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &cleanFirstPolicy{basePolicy{pool}}
	})
}

// --- LSN-based: clean first, then lowest-LSN dirty ---

type lsnPolicy struct{ basePolicy }

func (p *lsnPolicy) chooseUnpinned() *Buffer {
	for _, buff := range p.pool {
		if !buff.IsPinned() && buff.ModifyingTxn() == -1 {
			return buff
		}
	}
	lowest := math.MaxInt
	var candidate *Buffer
	for _, buff := range p.pool {
		if !buff.IsPinned() && buff.GetLSN() < lowest {
			lowest = buff.GetLSN()
			candidate = buff
		}
	}
	return candidate
}

// NewLSNBasedBufferMgr creates a buffer manager that evicts clean pages first,
// then the dirty page with the lowest LSN.
func NewLSNBasedBufferMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &lsnPolicy{basePolicy{pool}}
	})
}

// --- Naive with O(1) block lookup via hash table ---

type hashTablePolicy struct {
	basePolicy
	table map[file.BlockID]*Buffer
}

func (p *hashTablePolicy) findExisting(blk file.BlockID) *Buffer {
	return p.table[blk]
}

func (p *hashTablePolicy) onReplaced(buff *Buffer, newBlk file.BlockID) {
	if old := buff.Block(); old != nil {
		delete(p.table, *old)
	}
	p.table[newBlk] = buff
}

func (p *hashTablePolicy) chooseUnpinned() *Buffer {
	for _, buff := range p.pool {
		if !buff.IsPinned() {
			return buff
		}
	}
	return nil
}

// NewBufferMgrWithHashTable creates a naive buffer manager with O(1) block
// lookup backed by a hash table.
func NewBufferMgrWithHashTable(fm *file.FileMgr, lm *log.LogMgr, numbuffs int) *Mgr {
	return newMgr(fm, lm, numbuffs, func(pool []*Buffer) policy {
		return &hashTablePolicy{basePolicy: basePolicy{pool}, table: make(map[file.BlockID]*Buffer)}
	})
}
