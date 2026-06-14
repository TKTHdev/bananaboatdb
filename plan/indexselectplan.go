package plan

import (
	"github.com/TKTHdev/bananaboatdb/index"
	"github.com/TKTHdev/bananaboatdb/metadata"
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
)

// IndexSelectPlan is a leaf plan that uses an index to retrieve the rows of a
// table whose indexed field equals a constant.
type IndexSelectPlan struct {
	tp  *TablePlan
	ii  *metadata.IndexInfo
	val query.Constant
}

// NewIndexSelectPlan creates an index-select plan over the table plan, using the
// index described by ii to find rows whose indexed field equals val.
func NewIndexSelectPlan(tp *TablePlan, ii *metadata.IndexInfo, val query.Constant) *IndexSelectPlan {
	return &IndexSelectPlan{tp: tp, ii: ii, val: val}
}

// Open returns an IndexSelectScan over the table, driven by the opened index.
func (p *IndexSelectPlan) Open() (query.Scan, error) {
	s, err := p.tp.Open()
	if err != nil {
		return nil, err
	}
	ts := s.(*query.TableScan)
	idx := p.ii.Open()
	return index.NewIndexSelectScan(ts, idx, p.val)
}

// BlockAccessed estimates the block accesses: the index search plus one fetch per
// matching data record.
func (p *IndexSelectPlan) BlockAccessed() int {
	return p.ii.BlocksAccessed() + p.ii.RecordsOutput()
}

func (p *IndexSelectPlan) RecordsOutput() int          { return p.ii.RecordsOutput() }
func (p *IndexSelectPlan) DistinctValues(f string) int { return p.ii.DistinctValues(f) }
func (p *IndexSelectPlan) Schema() *record.Schema      { return p.tp.Schema() }

var _ Plan = (*IndexSelectPlan)(nil)
