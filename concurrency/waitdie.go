package concurrency

import (
	"sync"

	"github.com/TKTHdev/bananaboatdb/file"
)

// WaitDieLockTable manages shared and exclusive block locks using the wait-die
// deadlock-prevention scheme. On conflict, an older requester (lower txnum)
// waits; a younger requester dies (ErrLockAbort). Younger transactions never
// wait for older ones, so no deadlock can form.
type WaitDieLockTable struct {
	mu           sync.Mutex
	cond         *sync.Cond
	sLockHolders map[file.BlockID]map[int]bool
	xLockHolder  map[file.BlockID]int
}

// NewWaitDieLockTable creates an empty wait-die lock table.
func NewWaitDieLockTable() *WaitDieLockTable {
	lt := &WaitDieLockTable{
		sLockHolders: make(map[file.BlockID]map[int]bool),
		xLockHolder:  make(map[file.BlockID]int),
	}
	lt.cond = sync.NewCond(&lt.mu)
	return lt
}

// SLock acquires a shared lock. If an exclusive lock is held by a younger
// transaction the requester waits; if by an older transaction it dies.
func (lt *WaitDieLockTable) SLock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	for lt.hasXLockByOther(blk, txNum) {
		holder := lt.xLockHolder[blk]
		if txNum < holder { // requester is older -> wait
			lt.cond.Wait()
		} else { // requester is younger -> die
			return ErrLockAbort
		}
	}
	if lt.sLockHolders[blk] == nil {
		lt.sLockHolders[blk] = make(map[int]bool)
	}
	lt.sLockHolders[blk][txNum] = true
	return nil
}

// XLock acquires an exclusive lock (caller must hold an SLock). If all other
// shared holders are younger the requester waits; otherwise it dies.
func (lt *WaitDieLockTable) XLock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	for lt.hasOtherSLocks(blk, txNum) {
		oldestOther := lt.oldestOtherSLockHolder(blk, txNum)
		if txNum < oldestOther { // older than all others -> wait
			lt.cond.Wait()
		} else { // younger than some holder -> die
			return ErrLockAbort
		}
	}
	lt.xLockHolder[blk] = txNum
	return nil
}

// Unlock releases the transaction's lock on the block and wakes waiters.
func (lt *WaitDieLockTable) Unlock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	if holder, ok := lt.xLockHolder[blk]; ok && holder == txNum {
		delete(lt.xLockHolder, blk)
	}
	if holders, ok := lt.sLockHolders[blk]; ok {
		delete(holders, txNum)
		if len(holders) == 0 {
			delete(lt.sLockHolders, blk)
		}
	}
	lt.cond.Broadcast()
	return nil
}

func (lt *WaitDieLockTable) hasXLockByOther(blk file.BlockID, txNum int) bool {
	holder, ok := lt.xLockHolder[blk]
	return ok && holder != txNum
}

func (lt *WaitDieLockTable) hasOtherSLocks(blk file.BlockID, txNum int) bool {
	holders, ok := lt.sLockHolders[blk]
	if !ok {
		return false
	}
	for h := range holders {
		if h != txNum {
			return true
		}
	}
	return false
}

func (lt *WaitDieLockTable) oldestOtherSLockHolder(blk file.BlockID, txNum int) int {
	oldest := int(^uint(0) >> 1) // max int
	for h := range lt.sLockHolders[blk] {
		if h != txNum && h < oldest {
			oldest = h
		}
	}
	return oldest
}
