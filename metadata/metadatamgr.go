package metadata

import (
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// MetadataMgr aggregates the table, view, statistics, and index managers behind a
// single facade.
type MetadataMgr struct {
	tblMgr  *TableMgr
	viewMgr *ViewMgr
	statMgr *StatMgr
	idxMgr  *IndexMgr
}

// NewMetadataMgr initializes the underlying managers, creating catalogs if new.
func NewMetadataMgr(isNew bool, t *tx.Transaction) (*MetadataMgr, error) {
	tblMgr, err := NewTableMgr(isNew, t)
	if err != nil {
		return nil, err
	}
	viewMgr, err := NewViewMgr(isNew, tblMgr, t)
	if err != nil {
		return nil, err
	}
	statMgr, err := NewStatMgr(tblMgr, t)
	if err != nil {
		return nil, err
	}
	idxMgr, err := NewIndexMgr(isNew, tblMgr, statMgr, t)
	if err != nil {
		return nil, err
	}
	return &MetadataMgr{tblMgr: tblMgr, viewMgr: viewMgr, statMgr: statMgr, idxMgr: idxMgr}, nil
}

// CreateTable creates a new table with the given schema.
func (m *MetadataMgr) CreateTable(tblname string, sch *record.Schema, t *tx.Transaction) error {
	return m.tblMgr.CreateTable(tblname, sch, t)
}

// GetLayout returns the on-disk layout of the named table.
func (m *MetadataMgr) GetLayout(tblname string, t *tx.Transaction) (*record.Layout, error) {
	return m.tblMgr.GetLayout(tblname, t)
}

// CreateView records a new view definition.
func (m *MetadataMgr) CreateView(viewname, viewdef string, t *tx.Transaction) error {
	return m.viewMgr.CreateView(viewname, viewdef, t)
}

// GetViewDef returns the SQL text defining the view (bool false if none exists).
func (m *MetadataMgr) GetViewDef(viewname string, t *tx.Transaction) (string, bool, error) {
	return m.viewMgr.GetViewDef(viewname, t)
}

// CreateIndex records a new index definition.
func (m *MetadataMgr) CreateIndex(idxname, tblname, fldname string, t *tx.Transaction) error {
	return m.idxMgr.CreateIndex(idxname, tblname, fldname, t)
}

// GetIndexInfo returns the indexes defined on the table, keyed by indexed field.
func (m *MetadataMgr) GetIndexInfo(tblname string, t *tx.Transaction) (map[string]*IndexInfo, error) {
	return m.idxMgr.GetIndexInfo(tblname, t)
}

// GetStatInfo returns cached statistics for the table, refreshing if stale.
func (m *MetadataMgr) GetStatInfo(tblname string, layout *record.Layout, t *tx.Transaction) (*StatInfo, error) {
	return m.statMgr.GetStatInfo(tblname, layout, t)
}
