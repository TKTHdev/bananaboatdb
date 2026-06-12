package concurrency

import (
	"errors"
	"testing"
	"time"

	"github.com/TKTHdev/bananaboatdb/file"
)

func TestWaitDieSharedLocksCoexist(t *testing.T) {
	lt := NewWaitDieLockTable()
	blk := file.NewBlockID("t.tbl", 0)
	if err := lt.SLock(blk, 1); err != nil {
		t.Fatal(err)
	}
	if err := lt.SLock(blk, 2); err != nil {
		t.Fatalf("two shared locks should coexist: %v", err)
	}
}

func TestWaitDieYoungerDiesOnXConflict(t *testing.T) {
	lt := NewWaitDieLockTable()
	blk := file.NewBlockID("t.tbl", 0)
	// Older tx 1 holds a shared lock.
	if err := lt.SLock(blk, 1); err != nil {
		t.Fatal(err)
	}
	// Younger tx 2 also shares, then tries to upgrade to X -> must die.
	if err := lt.SLock(blk, 2); err != nil {
		t.Fatal(err)
	}
	if err := lt.XLock(blk, 2); !errors.Is(err, ErrLockAbort) {
		t.Fatalf("younger XLock over older SLock should abort, got %v", err)
	}
}

func TestConcurrencyMgrUpgradeAndRelease(t *testing.T) {
	ResetLockTable()
	cm := NewConcurrencyMgr(1)
	blk := file.NewBlockID("t.tbl", 0)
	if err := cm.SLock(blk); err != nil {
		t.Fatal(err)
	}
	if err := cm.XLock(blk); err != nil { // upgrade
		t.Fatal(err)
	}
	if !cm.hasXLock(blk) {
		t.Error("expected block to be X-locked after upgrade")
	}
	if err := cm.Release(); err != nil {
		t.Fatal(err)
	}
	if len(cm.locks) != 0 {
		t.Error("Release should clear held locks")
	}
}

func TestWoundWaitOlderWoundsYounger(t *testing.T) {
	lt := NewWoundWaitLockTable()
	blk := file.NewBlockID("t.tbl", 0)
	// Younger tx 2 holds a shared lock.
	if err := lt.SLock(blk, 2); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		// Older tx 1 shares, then upgrades to X: it wounds tx 2 and waits.
		if err := lt.SLock(blk, 1); err != nil {
			done <- err
			return
		}
		done <- lt.XLock(blk, 1)
	}()

	// Give tx 1 time to wound tx 2 and block on the upgrade.
	time.Sleep(100 * time.Millisecond)

	// tx 2 discovers it was wounded on its next lock-table operation.
	if err := lt.SLock(file.NewBlockID("t.tbl", 1), 2); !errors.Is(err, ErrLockAbort) {
		t.Fatalf("wounded tx should abort on next op, got %v", err)
	}
	// tx 2 rolls back and releases, letting tx 1's upgrade complete.
	if err := lt.Unlock(blk, 2); err != nil {
		t.Fatalf("release after rollback should succeed, got %v", err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("older tx upgrade should eventually succeed, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("older tx upgrade did not complete after younger released")
	}
}
