package buffer

import (
	"errors"
	"sync"
	"time"

	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
)

// ErrBufferAbort is returned when a pin request cannot be satisfied because no
// buffer became available within the maximum wait time.
var ErrBufferAbort = errors.New("buffer: pin request aborted (no buffer available)")

// DefaultMaxWait is the default time a pin request waits before aborting.
const DefaultMaxWait = 10 * time.Second

// policy encapsulates a replacement strategy. The single concrete Mgr delegates
// all eviction decisions to its policy, replacing the C# template-method
// inheritance hierarchy with composition.
type policy interface {
	findExisting(blk file.BlockID) *Buffer
	chooseUnpinned() *Buffer
	onReplaced(buff *Buffer, newBlk file.BlockID)
	onUnpinned(buff *Buffer)
}

// basePolicy supplies the default behaviors (linear scan, no-op hooks) that most
// policies inherit. Concrete policies embed it and override what they need.
type basePolicy struct {
	pool []*Buffer
}

func (b *basePolicy) findExisting(blk file.BlockID) *Buffer {
	for _, buf := range b.pool {
		if bb := buf.Block(); bb != nil && bb.Equals(blk) {
			return buf
		}
	}
	return nil
}

func (b *basePolicy) onReplaced(*Buffer, file.BlockID) {}
func (b *basePolicy) onUnpinned(*Buffer)               {}

// Mgr is the buffer manager. There is a single concrete manager type; the
// replacement strategy varies via its policy field.
type Mgr struct {
	pool         []*Buffer
	numAvailable int
	pol          policy
	mu           sync.Mutex
	cond         *sync.Cond
	maxWait      time.Duration
}

func newMgr(fm *file.FileMgr, lm *log.LogMgr, numbuffs int, makePolicy func(pool []*Buffer) policy) *Mgr {
	pool := make([]*Buffer, numbuffs)
	for i := range pool {
		pool[i] = NewBuffer(fm, lm)
	}
	m := &Mgr{
		pool:         pool,
		numAvailable: numbuffs,
		maxWait:      DefaultMaxWait,
	}
	m.cond = sync.NewCond(&m.mu)
	m.pol = makePolicy(pool)
	return m
}

// SetMaxWait overrides how long Pin waits before aborting. Intended for tests.
func (m *Mgr) SetMaxWait(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.maxWait = d
}

// Available returns the number of unpinned buffers.
func (m *Mgr) Available() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.numAvailable
}

// FlushAll flushes all dirty buffers modified by the given transaction.
func (m *Mgr) FlushAll(txnum int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, buff := range m.pool {
		if buff.ModifyingTxn() == txnum {
			if err := buff.Flush(); err != nil {
				return err
			}
		}
	}
	return nil
}

// FlushAllDirty flushes every dirty buffer regardless of transaction. It
// corresponds to the parameterless FlushAll overload in the C# original.
func (m *Mgr) FlushAllDirty() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, buff := range m.pool {
		if buff.ModifyingTxn() >= 0 {
			if err := buff.Flush(); err != nil {
				return err
			}
		}
	}
	return nil
}

// Pin pins the buffer holding the given block, blocking until a buffer is
// available or the wait times out (returning ErrBufferAbort).
func (m *Mgr) Pin(blk file.BlockID) (*Buffer, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	deadline := time.Now().Add(m.maxWait)
	buff, err := m.tryToPin(blk)
	if err != nil {
		return nil, err
	}
	for buff == nil && time.Now().Before(deadline) {
		m.timedWait(deadline)
		buff, err = m.tryToPin(blk)
		if err != nil {
			return nil, err
		}
	}
	if buff == nil {
		return nil, ErrBufferAbort
	}
	return buff, nil
}

// Unpin unpins the given buffer, making it eligible for replacement once fully
// unpinned, and wakes any waiting pinners.
func (m *Mgr) Unpin(buff *Buffer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	buff.Unpin()
	m.pol.onUnpinned(buff)
	if !buff.IsPinned() {
		m.numAvailable++
		m.cond.Broadcast()
	}
}

func (m *Mgr) tryToPin(blk file.BlockID) (*Buffer, error) {
	buff := m.pol.findExisting(blk)
	if buff == nil {
		buff = m.pol.chooseUnpinned()
		if buff == nil {
			return nil, nil
		}
		m.pol.onReplaced(buff, blk)
		if err := buff.AssignToBlock(blk); err != nil {
			return nil, err
		}
	}
	if !buff.IsPinned() {
		m.numAvailable--
	}
	buff.Pin()
	return buff, nil
}

// timedWait waits on the condition variable but guarantees a wakeup by the
// deadline (sync.Cond has no timed wait of its own).
func (m *Mgr) timedWait(deadline time.Time) {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return
	}
	timer := time.AfterFunc(remaining, func() {
		m.mu.Lock()
		m.cond.Broadcast()
		m.mu.Unlock()
	})
	m.cond.Wait()
	timer.Stop()
}
