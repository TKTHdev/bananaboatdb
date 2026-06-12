// Package concurrency provides lock-based concurrency control. A global lock
// table grants shared/exclusive locks per block and prevents deadlocks using a
// wait-die or wound-wait scheme. A per-transaction ConcurrencyMgr tracks the
// locks a transaction holds and enforces lock upgrading (an exclusive lock is
// always preceded by a shared lock).
package concurrency

import (
	"errors"

	"github.com/TKTHdev/bananaboatdb/file"
)

// ErrLockAbort is returned when a lock request must abort to prevent deadlock.
var ErrLockAbort = errors.New("concurrency: lock request aborted")

// LockTable is the global lock table shared by all transactions. Implementations
// decide how to resolve conflicts (wait-die, wound-wait, ...). Locks are taken
// per BlockID. Transactions are identified by number; a lower number is older.
type LockTable interface {
	// SLock grants a shared (read) lock, blocking or aborting per policy.
	SLock(blk file.BlockID, txNum int) error
	// XLock grants an exclusive (write) lock; the caller must already hold an SLock.
	XLock(blk file.BlockID, txNum int) error
	// Unlock releases the lock the transaction holds on the block.
	Unlock(blk file.BlockID, txNum int) error
}
