// Package metadata implements the catalog: table, view, statistics, and index
// managers. Catalog data is itself stored in ordinary tables (tblcat, fldcat,
// viewcat, idxcat) accessed through TableScan.
package metadata

import (
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// MaxName is the maximum length (in characters) of a table or field name.
const MaxName = 16

// TableMgr manages the table catalog (tblcat) and field catalog (fldcat).
type TableMgr struct {
	tcatLayout *record.Layout
	fcatLayout *record.Layout
}

// NewTableMgr initializes the table manager, creating the catalog tables when
// the database is new.
func NewTableMgr(isNew bool, t *tx.Transaction) (*TableMgr, error) {
	tcatSchema := record.NewSchema()
	tcatSchema.AddStringField("tblname", MaxName)
	tcatSchema.AddIntField("slotsize")

	fcatSchema := record.NewSchema()
	fcatSchema.AddStringField("tblname", MaxName)
	fcatSchema.AddStringField("fldname", MaxName)
	fcatSchema.AddIntField("type")
	fcatSchema.AddIntField("length")
	fcatSchema.AddIntField("offset")

	tm := &TableMgr{
		tcatLayout: record.NewLayout(tcatSchema),
		fcatLayout: record.NewLayout(fcatSchema),
	}
	if isNew {
		if err := tm.CreateTable("tblcat", tcatSchema, t); err != nil {
			return nil, err
		}
		if err := tm.CreateTable("fldcat", fcatSchema, t); err != nil {
			return nil, err
		}
	}
	return tm, nil
}

// CreateTable records a new table: one row in tblcat and one row per field in fldcat.
func (tm *TableMgr) CreateTable(tblname string, sch *record.Schema, t *tx.Transaction) error {
	layout := record.NewLayout(sch)

	tcat, err := query.NewTableScan(t, "tblcat", tm.tcatLayout)
	if err != nil {
		return err
	}
	if err := tcat.Insert(); err != nil {
		return err
	}
	if err := tcat.SetString("tblname", tblname); err != nil {
		return err
	}
	if err := tcat.SetInt("slotsize", layout.GetSlotSize()); err != nil {
		return err
	}
	if err := tcat.Close(); err != nil {
		return err
	}

	fcat, err := query.NewTableScan(t, "fldcat", tm.fcatLayout)
	if err != nil {
		return err
	}
	for _, fldname := range sch.Fields() {
		if err := fcat.Insert(); err != nil {
			return err
		}
		if err := fcat.SetString("tblname", tblname); err != nil {
			return err
		}
		if err := fcat.SetString("fldname", fldname); err != nil {
			return err
		}
		if err := fcat.SetInt("type", sch.Type(fldname)); err != nil {
			return err
		}
		if err := fcat.SetInt("length", sch.Length(fldname)); err != nil {
			return err
		}
		if err := fcat.SetInt("offset", layout.GetOffset(fldname)); err != nil {
			return err
		}
	}
	return fcat.Close()
}

// GetLayout reconstructs the on-disk layout of the named table from the catalogs.
func (tm *TableMgr) GetLayout(tblname string, t *tx.Transaction) (*record.Layout, error) {
	size := -1
	tcat, err := query.NewTableScan(t, "tblcat", tm.tcatLayout)
	if err != nil {
		return nil, err
	}
	for {
		ok, err := tcat.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		name, err := tcat.GetString("tblname")
		if err != nil {
			return nil, err
		}
		if name == tblname {
			if size, err = tcat.GetInt("slotsize"); err != nil {
				return nil, err
			}
			break
		}
	}
	if err := tcat.Close(); err != nil {
		return nil, err
	}

	sch := record.NewSchema()
	offsets := make(map[string]int)
	fcat, err := query.NewTableScan(t, "fldcat", tm.fcatLayout)
	if err != nil {
		return nil, err
	}
	for {
		ok, err := fcat.Next()
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		name, err := fcat.GetString("tblname")
		if err != nil {
			return nil, err
		}
		if name != tblname {
			continue
		}
		fldname, err := fcat.GetString("fldname")
		if err != nil {
			return nil, err
		}
		fldtype, err := fcat.GetInt("type")
		if err != nil {
			return nil, err
		}
		fldlen, err := fcat.GetInt("length")
		if err != nil {
			return nil, err
		}
		offset, err := fcat.GetInt("offset")
		if err != nil {
			return nil, err
		}
		offsets[fldname] = offset
		sch.AddField(fldname, fldtype, fldlen)
	}
	if err := fcat.Close(); err != nil {
		return nil, err
	}
	return record.NewLayoutFromMetadata(sch, offsets, size), nil
}
