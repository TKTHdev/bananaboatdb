package metadata

import (
	"sync"

	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// StatMgr computes and caches per-table statistics, refreshing them periodically.
type StatMgr struct {
	mu         sync.Mutex
	tblMgr     *TableMgr
	tablestats map[string]*StatInfo
	numcalls   int
}

// NewStatMgr creates a statistics manager and performs an initial refresh.
func NewStatMgr(tblMgr *TableMgr, t *tx.Transaction) (*StatMgr, error) {
	sm := &StatMgr{tblMgr: tblMgr}
	if err := sm.refreshStatistics(t); err != nil {
		return nil, err
	}
	return sm, nil
}

// GetStatInfo returns cached statistics for a table, computing them on demand and
// triggering a full refresh after every 100 calls.
func (sm *StatMgr) GetStatInfo(tblname string, layout *record.Layout, t *tx.Transaction) (*StatInfo, error) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.numcalls++
	if sm.numcalls > 100 {
		if err := sm.refreshStatisticsLocked(t); err != nil {
			return nil, err
		}
	}
	if si, ok := sm.tablestats[tblname]; ok {
		return si, nil
	}
	si, err := calcTableStats(tblname, layout, t)
	if err != nil {
		return nil, err
	}
	sm.tablestats[tblname] = si
	return si, nil
}

func (sm *StatMgr) refreshStatistics(t *tx.Transaction) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	return sm.refreshStatisticsLocked(t)
}

func (sm *StatMgr) refreshStatisticsLocked(t *tx.Transaction) error {
	sm.tablestats = make(map[string]*StatInfo)
	sm.numcalls = 0
	tcatlayout, err := sm.tblMgr.GetLayout("tblcat", t)
	if err != nil {
		return err
	}
	tcat, err := query.NewTableScan(t, "tblcat", tcatlayout)
	if err != nil {
		return err
	}
	for {
		ok, err := tcat.Next()
		if err != nil {
			return err
		}
		if !ok {
			break
		}
		tblname, err := tcat.GetString("tblname")
		if err != nil {
			return err
		}
		layout, err := sm.tblMgr.GetLayout(tblname, t)
		if err != nil {
			return err
		}
		si, err := calcTableStats(tblname, layout, t)
		if err != nil {
			return err
		}
		sm.tablestats[tblname] = si
	}
	return tcat.Close()
}

func calcTableStats(tblname string, layout *record.Layout, t *tx.Transaction) (*StatInfo, error) {
	numRecs := 0
	numblocks := 0
	ts, err := query.NewTableScan(t, tblname, layout)
	if err != nil {
		return nil, err
	}
	for {
		ok, err := ts.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		numRecs++
		numblocks = ts.GetRid().BlockNumber() + 1
	}
	if err := ts.Close(); err != nil {
		return nil, err
	}
	return NewStatInfo(numblocks, numRecs), nil
}
