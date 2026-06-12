package concurrency

import (
	"sync"

	"github.com/TKTHdev/bananaboatdb/file"
)

// The global lock table is shared by all transactions. It can be swapped to
// simulate a database restart (which discards all in-flight locks) in tests.
var (
	lockTableMu     sync.Mutex
	globalLockTable LockTable = NewWaitDieLockTable()
)

// ResetLockTable replaces the global lock table with a fresh wait-die table.
func ResetLockTable() {
	lockTableMu.Lock()
	defer lockTableMu.Unlock()
	globalLockTable = NewWaitDieLockTable()
}

// ResetLockTableWith replaces the global lock table with the given implementation.
func ResetLockTableWith(lt LockTable) {
	lockTableMu.Lock()
	defer lockTableMu.Unlock()
	globalLockTable = lt
}

func currentLockTable() LockTable {
	lockTableMu.Lock()
	defer lockTableMu.Unlock()
	return globalLockTable
}

// ConcurrencyMgr is the per-transaction concurrency manager. It tracks the locks
// the transaction holds and delegates to the global lock table, enforcing lock
// upgrading (an XLock is always preceded by an SLock).
type ConcurrencyMgr struct {
	lockTable LockTable
	locks     map[file.BlockID]string
	txNum     int
}

// NewConcurrencyMgr creates a concurrency manager bound to the given transaction,
// using the current global lock table.
func NewConcurrencyMgr(txNum int) *ConcurrencyMgr {
	return &ConcurrencyMgr{
		lockTable: currentLockTable(),
		locks:     make(map[file.BlockID]string),
		txNum:     txNum,
	}
}

// SLock acquires a shared lock on the block if one is not already held.
func (c *ConcurrencyMgr) SLock(blk file.BlockID) error {
	if _, ok := c.locks[blk]; ok {
		return nil
	}
	if err := c.lockTable.SLock(blk, c.txNum); err != nil {
		return err
	}
	c.locks[blk] = "S"
	return nil
}

// XLock acquires an exclusive lock on the block, upgrading from a shared lock if
// needed.
func (c *ConcurrencyMgr) XLock(blk file.BlockID) error {
	if c.hasXLock(blk) {
		return nil
	}
	if err := c.SLock(blk); err != nil {
		return err
	}
	if err := c.lockTable.XLock(blk, c.txNum); err != nil {
		return err
	}
	c.locks[blk] = "X"
	return nil
}

// Release releases all locks held by this transaction. It returns the first
// error encountered (e.g. a wound notification); the locks map is cleared only
// on success.
func (c *ConcurrencyMgr) Release() error {
	for blk := range c.locks {
		if err := c.lockTable.Unlock(blk, c.txNum); err != nil {
			return err
		}
	}
	c.locks = make(map[file.BlockID]string)
	return nil
}

func (c *ConcurrencyMgr) hasXLock(blk file.BlockID) bool {
	return c.locks[blk] == "X"
}
