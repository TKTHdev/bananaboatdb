package metadata

import (
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// IndexMgr manages the index catalog (idxcat).
type IndexMgr struct {
	layout  *record.Layout
	tblMgr  *TableMgr
	statMgr *StatMgr
}

// NewIndexMgr initializes the index manager, creating idxcat when the database is new.
func NewIndexMgr(isNew bool, tblMgr *TableMgr, statMgr *StatMgr, t *tx.Transaction) (*IndexMgr, error) {
	if isNew {
		sch := record.NewSchema()
		sch.AddStringField("indexname", MaxName)
		sch.AddStringField("tablename", MaxName)
		sch.AddStringField("fieldname", MaxName)
		if err := tblMgr.CreateTable("idxcat", sch, t); err != nil {
			return nil, err
		}
	}
	layout, err := tblMgr.GetLayout("idxcat", t)
	if err != nil {
		return nil, err
	}
	return &IndexMgr{layout: layout, tblMgr: tblMgr, statMgr: statMgr}, nil
}

// CreateIndex records a new index in the catalog (the index structure itself is
// not built here).
func (im *IndexMgr) CreateIndex(idxname, tblname, fldname string, t *tx.Transaction) error {
	ts, err := query.NewTableScan(t, "idxcat", im.layout)
	if err != nil {
		return err
	}
	if err := ts.Insert(); err != nil {
		return err
	}
	if err := ts.SetString("indexname", idxname); err != nil {
		return err
	}
	if err := ts.SetString("tablename", tblname); err != nil {
		return err
	}
	if err := ts.SetString("fieldname", fldname); err != nil {
		return err
	}
	return ts.Close()
}

// GetIndexInfo returns every index defined on the table, keyed by indexed field.
func (im *IndexMgr) GetIndexInfo(tblname string, t *tx.Transaction) (map[string]*IndexInfo, error) {
	result := make(map[string]*IndexInfo)
	ts, err := query.NewTableScan(t, "idxcat", im.layout)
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
		table, err := ts.GetString("tablename")
		if err != nil {
			return nil, err
		}
		if table != tblname {
			continue
		}
		idxname, err := ts.GetString("indexname")
		if err != nil {
			return nil, err
		}
		fldname, err := ts.GetString("fieldname")
		if err != nil {
			return nil, err
		}
		tblLayout, err := im.tblMgr.GetLayout(tblname, t)
		if err != nil {
			return nil, err
		}
		tblsi, err := im.statMgr.GetStatInfo(tblname, tblLayout, t)
		if err != nil {
			return nil, err
		}
		result[fldname] = NewIndexInfo(idxname, fldname, tblLayout.GetSchema(), t, tblsi)
	}
	if err := ts.Close(); err != nil {
		return nil, err
	}
	return result, nil
}
