package metadata

import (
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

const maxViewDef = 100

// ViewMgr manages the view catalog (viewcat).
type ViewMgr struct {
	tblMgr *TableMgr
}

// NewViewMgr initializes the view manager, creating viewcat when the database is new.
func NewViewMgr(isNew bool, tblMgr *TableMgr, t *tx.Transaction) (*ViewMgr, error) {
	vm := &ViewMgr{tblMgr: tblMgr}
	if isNew {
		sch := record.NewSchema()
		sch.AddStringField("viewname", MaxName)
		sch.AddStringField("viewdef", maxViewDef)
		if err := tblMgr.CreateTable("viewcat", sch, t); err != nil {
			return nil, err
		}
	}
	return vm, nil
}

// CreateView records a new view definition in the catalog.
func (vm *ViewMgr) CreateView(vname, vdef string, t *tx.Transaction) error {
	layout, err := vm.tblMgr.GetLayout("viewcat", t)
	if err != nil {
		return err
	}
	ts, err := query.NewTableScan(t, "viewcat", layout)
	if err != nil {
		return err
	}
	if err := ts.Insert(); err != nil {
		return err
	}
	if err := ts.SetString("viewname", vname); err != nil {
		return err
	}
	if err := ts.SetString("viewdef", vdef); err != nil {
		return err
	}
	return ts.Close()
}

// GetViewDef returns the SQL text defining the named view. The bool is false if
// no such view exists.
func (vm *ViewMgr) GetViewDef(vname string, t *tx.Transaction) (string, bool, error) {
	layout, err := vm.tblMgr.GetLayout("viewcat", t)
	if err != nil {
		return "", false, err
	}
	ts, err := query.NewTableScan(t, "viewcat", layout)
	if err != nil {
		return "", false, err
	}
	defer ts.Close()
	for {
		ok, err := ts.Next()
		if err != nil {
			return "", false, err
		}
		if !ok {
			break
		}
		name, err := ts.GetString("viewname")
		if err != nil {
			return "", false, err
		}
		if name == vname {
			def, err := ts.GetString("viewdef")
			if err != nil {
				return "", false, err
			}
			return def, true, nil
		}
	}
	return "", false, nil
}
