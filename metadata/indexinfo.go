package metadata

import (
	"github.com/TKTHdev/bananaboatdb/index"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// IndexInfo describes a single index on a table field: the layout used to store
// its records and the cost estimates the planner uses.
type IndexInfo struct {
	idxname   string
	fldname   string
	tx        *tx.Transaction
	tblSchema *record.Schema
	idxLayout *record.Layout
	si        *StatInfo
}

// NewIndexInfo creates an IndexInfo describing the named index on the field.
func NewIndexInfo(idxname, fldname string, tblSchema *record.Schema, t *tx.Transaction, si *StatInfo) *IndexInfo {
	ii := &IndexInfo{
		idxname:   idxname,
		fldname:   fldname,
		tx:        t,
		tblSchema: tblSchema,
		si:        si,
	}
	ii.idxLayout = ii.createIdxLayout()
	return ii
}

// Open opens this index, returning an index.Index for searching and updating it.
func (ii *IndexInfo) Open() index.Index {
	return index.NewHashIndex(ii.tx, ii.idxname, ii.idxLayout)
}

// BlocksAccessed estimates the block accesses required to search the index.
func (ii *IndexInfo) BlocksAccessed() int {
	rpb := ii.tx.BlockSize() / ii.idxLayout.GetSlotSize()
	numblocks := ii.si.RecordsOutput() / rpb
	// HashIndex.searchCost is not implemented; use a simple estimate.
	return numblocks / rpb
}

// RecordsOutput estimates the records returned for an equality lookup.
func (ii *IndexInfo) RecordsOutput() int {
	return ii.si.RecordsOutput() / ii.si.DistinctValues(ii.fldname)
}

// DistinctValues estimates the distinct-value count for a field after applying
// this index (1 for the indexed field itself).
func (ii *IndexInfo) DistinctValues(fname string) int {
	if ii.fldname == fname {
		return 1
	}
	return ii.si.DistinctValues(ii.fldname)
}

func (ii *IndexInfo) createIdxLayout() *record.Layout {
	sch := record.NewSchema()
	sch.AddIntField("block")
	sch.AddIntField("id")
	if ii.tblSchema.Type(ii.fldname) == record.Integer {
		sch.AddIntField("dataval")
	} else {
		sch.AddStringField("dataval", ii.tblSchema.Length(ii.fldname))
	}
	return record.NewLayout(sch)
}
