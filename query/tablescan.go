package query

import (
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// TableScan is an UpdateScan that walks every record in a single table by
// iterating block-by-block over the table's file.
type TableScan struct {
	tx          *tx.Transaction
	layout      *record.Layout
	rp          *record.RecordPage
	filename    string
	currentSlot int
}

// NewTableScan opens a scan against the named table, appending an initial block
// if the table file is empty.
func NewTableScan(t *tx.Transaction, tblname string, layout *record.Layout) (*TableScan, error) {
	ts := &TableScan{tx: t, layout: layout, filename: tblname + ".tbl"}
	sz, err := t.Size(ts.filename)
	if err != nil {
		return nil, err
	}
	if sz == 0 {
		err = ts.moveToNewBlock()
	} else {
		err = ts.moveToBlock(0)
	}
	if err != nil {
		return nil, err
	}
	return ts, nil
}

// BeforeFirst repositions the scan before the first record.
func (ts *TableScan) BeforeFirst() error { return ts.moveToBlock(0) }

// Next advances to the next used record, crossing blocks as needed.
func (ts *TableScan) Next() (bool, error) {
	var err error
	if ts.currentSlot, err = ts.rp.NextAfter(ts.currentSlot); err != nil {
		return false, err
	}
	for ts.currentSlot < 0 {
		last, err := ts.atLastBlock()
		if err != nil {
			return false, err
		}
		if last {
			return false, nil
		}
		if err := ts.moveToBlock(ts.rp.Block().Number() + 1); err != nil {
			return false, err
		}
		if ts.currentSlot, err = ts.rp.NextAfter(ts.currentSlot); err != nil {
			return false, err
		}
	}
	return true, nil
}

// GetInt returns the integer value of the field in the current record.
func (ts *TableScan) GetInt(fieldname string) (int, error) {
	return ts.rp.GetInt(ts.currentSlot, fieldname)
}

// GetString returns the string value of the field in the current record.
func (ts *TableScan) GetString(fieldname string) (string, error) {
	return ts.rp.GetString(ts.currentSlot, fieldname)
}

// GetVal returns the field value as a Constant.
func (ts *TableScan) GetVal(fieldname string) (Constant, error) {
	if ts.layout.GetSchema().Type(fieldname) == record.Integer {
		v, err := ts.GetInt(fieldname)
		if err != nil {
			return Constant{}, err
		}
		return NewIntConstant(v), nil
	}
	s, err := ts.GetString(fieldname)
	if err != nil {
		return Constant{}, err
	}
	return NewStringConstant(s), nil
}

// HasField reports whether the table's schema has the field.
func (ts *TableScan) HasField(fieldname string) bool {
	return ts.layout.GetSchema().HasField(fieldname)
}

// Close unpins the current record page.
func (ts *TableScan) Close() error {
	if ts.rp != nil {
		ts.tx.Unpin(ts.rp.Block())
	}
	return nil
}

// SetInt stores an integer in the field of the current record.
func (ts *TableScan) SetInt(fieldname string, val int) error {
	return ts.rp.SetInt(ts.currentSlot, fieldname, val)
}

// SetString stores a string in the field of the current record.
func (ts *TableScan) SetString(fieldname string, val string) error {
	return ts.rp.SetString(ts.currentSlot, fieldname, val)
}

// SetVal stores a typed value in the field of the current record.
func (ts *TableScan) SetVal(fieldname string, val Constant) error {
	if ts.layout.GetSchema().Type(fieldname) == record.Integer {
		return ts.SetInt(fieldname, val.AsInt())
	}
	return ts.SetString(fieldname, val.AsString())
}

// Insert positions the scan on a new empty record, allocating a block if needed.
func (ts *TableScan) Insert() error {
	var err error
	if ts.currentSlot, err = ts.rp.InsertAfter(ts.currentSlot); err != nil {
		return err
	}
	for ts.currentSlot < 0 {
		last, err := ts.atLastBlock()
		if err != nil {
			return err
		}
		if last {
			if err := ts.moveToNewBlock(); err != nil {
				return err
			}
		} else {
			if err := ts.moveToBlock(ts.rp.Block().Number() + 1); err != nil {
				return err
			}
		}
		if ts.currentSlot, err = ts.rp.InsertAfter(ts.currentSlot); err != nil {
			return err
		}
	}
	return nil
}

// Delete deletes the current record.
func (ts *TableScan) Delete() error { return ts.rp.Delete(ts.currentSlot) }

// GetRid returns the record identifier of the current record.
func (ts *TableScan) GetRid() record.RID {
	return record.NewRID(ts.rp.Block().Number(), ts.currentSlot)
}

// MoveToRid positions the scan on the record with the given identifier.
func (ts *TableScan) MoveToRid(rid record.RID) error {
	if err := ts.Close(); err != nil {
		return err
	}
	blk := file.NewBlockID(ts.filename, rid.BlockNumber())
	rp, err := record.NewRecordPage(ts.tx, blk, ts.layout)
	if err != nil {
		return err
	}
	ts.rp = rp
	ts.currentSlot = rid.Slot()
	return nil
}

func (ts *TableScan) moveToBlock(blknum int) error {
	if err := ts.Close(); err != nil {
		return err
	}
	blk := file.NewBlockID(ts.filename, blknum)
	rp, err := record.NewRecordPage(ts.tx, blk, ts.layout)
	if err != nil {
		return err
	}
	ts.rp = rp
	ts.currentSlot = -1
	return nil
}

func (ts *TableScan) moveToNewBlock() error {
	if err := ts.Close(); err != nil {
		return err
	}
	blk, err := ts.tx.Append(ts.filename)
	if err != nil {
		return err
	}
	rp, err := record.NewRecordPage(ts.tx, blk, ts.layout)
	if err != nil {
		return err
	}
	ts.rp = rp
	if err := ts.rp.Format(); err != nil {
		return err
	}
	ts.currentSlot = -1
	return nil
}

func (ts *TableScan) atLastBlock() (bool, error) {
	sz, err := ts.tx.Size(ts.filename)
	if err != nil {
		return false, err
	}
	return ts.rp.Block().Number() == sz-1, nil
}

var _ UpdateScan = (*TableScan)(nil)
