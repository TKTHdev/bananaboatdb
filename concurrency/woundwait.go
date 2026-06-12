package concurrency

import (
	"sync"

	"github.com/TKTHdev/bananaboatdb/file"
)

// WoundWaitLockTable manages shared and exclusive block locks using the
// wound-wait deadlock-prevention scheme. On conflict, an older requester wounds
// the younger holder (marks it for abort) and waits; a younger requester just
// waits. A wounded transaction discovers its fate (ErrLockAbort) on its next
// lock-table operation.
type WoundWaitLockTable struct {
	mu           sync.Mutex
	cond         *sync.Cond
	sLockHolders map[file.BlockID]map[int]bool
	xLockHolder  map[file.BlockID]int
	wounded      map[int]bool
}

// NewWoundWaitLockTable creates an empty wound-wait lock table.
func NewWoundWaitLockTable() *WoundWaitLockTable {
	lt := &WoundWaitLockTable{
		sLockHolders: make(map[file.BlockID]map[int]bool),
		xLockHolder:  make(map[file.BlockID]int),
		wounded:      make(map[int]bool),
	}
	lt.cond = sync.NewCond(&lt.mu)
	return lt
}

// SLock acquires a shared lock, wounding a younger exclusive holder if the
// requester is older.
func (lt *WoundWaitLockTable) SLock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	for lt.hasXLockByOther(blk, txNum) {
		if err := lt.throwIfWounded(txNum); err != nil {
			return err
		}
		holder := lt.xLockHolder[blk]
		if txNum < holder { // older requester wounds the younger holder
			lt.wounded[holder] = true
		}
		lt.cond.Wait()
	}
	if err := lt.throwIfWounded(txNum); err != nil {
		return err
	}
	if lt.sLockHolders[blk] == nil {
		lt.sLockHolders[blk] = make(map[int]bool)
	}
	lt.sLockHolders[blk][txNum] = true
	return nil
}

// XLock acquires an exclusive lock (caller must hold an SLock), wounding any
// younger shared holders if the requester is older.
func (lt *WoundWaitLockTable) XLock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	for lt.hasOtherSLocks(blk, txNum) {
		if err := lt.throwIfWounded(txNum); err != nil {
			return err
		}
		for holder := range lt.sLockHolders[blk] {
			if holder != txNum && txNum < holder {
				lt.wounded[holder] = true
			}
		}
		lt.cond.Wait()
	}
	if err := lt.throwIfWounded(txNum); err != nil {
		return err
	}
	lt.xLockHolder[blk] = txNum
	return nil
}

// Unlock releases the transaction's lock. If the transaction was wounded it
// returns ErrLockAbort without releasing, so the caller can roll back first; the
// release during rollback then proceeds normally.
func (lt *WoundWaitLockTable) Unlock(blk file.BlockID, txNum int) error {
	lt.mu.Lock()
	defer lt.mu.Unlock()
	if lt.wounded[txNum] {
		delete(lt.wounded, txNum)
		return ErrLockAbort
	}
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

func (lt *WoundWaitLockTable) throwIfWounded(txNum int) error {
	if lt.wounded[txNum] {
		delete(lt.wounded, txNum)
		return ErrLockAbort
	}
	return nil
}

func (lt *WoundWaitLockTable) hasXLockByOther(blk file.BlockID, txNum int) bool {
	holder, ok := lt.xLockHolder[blk]
	return ok && holder != txNum
}

func (lt *WoundWaitLockTable) hasOtherSLocks(blk file.BlockID, txNum int) bool {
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
