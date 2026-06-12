// Package plan turns parsed SQL into executable query plans and runs update/DDL
// statements. A Plan is a logical tree node that reports cost estimates and opens
// into a query.Scan.
package plan

import (
	"github.com/TKTHdev/bananaboatdb/metadata"
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// Plan is a logical query-plan node.
type Plan interface {
	// Open returns a fresh scan over this plan's result rows.
	Open() (query.Scan, error)
	// BlockAccessed estimates the block accesses required to evaluate the plan.
	BlockAccessed() int
	// RecordsOutput estimates the number of rows produced.
	RecordsOutput() int
	// DistinctValues estimates the distinct values produced for a field.
	DistinctValues(fldname string) int
	// Schema returns the schema of the produced rows.
	Schema() *record.Schema
}

// TablePlan is a leaf plan scanning a single base table.
type TablePlan struct {
	tx      *tx.Transaction
	tblname string
	layout  *record.Layout
	si      *metadata.StatInfo
}

// NewTablePlan creates a plan for the table, loading its layout and statistics.
func NewTablePlan(tblname string, t *tx.Transaction, md *metadata.MetadataMgr) (*TablePlan, error) {
	layout, err := md.GetLayout(tblname, t)
	if err != nil {
		return nil, err
	}
	si, err := md.GetStatInfo(tblname, layout, t)
	if err != nil {
		return nil, err
	}
	return &TablePlan{tx: t, tblname: tblname, layout: layout, si: si}, nil
}

// Open returns a TableScan over the base table.
func (p *TablePlan) Open() (query.Scan, error) {
	return query.NewTableScan(p.tx, p.tblname, p.layout)
}

func (p *TablePlan) BlockAccessed() int          { return p.si.BlocksAccessed() }
func (p *TablePlan) RecordsOutput() int          { return p.si.RecordsOutput() }
func (p *TablePlan) DistinctValues(f string) int { return p.si.DistinctValues(f) }
func (p *TablePlan) Schema() *record.Schema      { return p.layout.GetSchema() }

// SelectPlan applies a predicate to the rows of an underlying plan.
type SelectPlan struct {
	p    Plan
	pred *query.Predicate
}

// NewSelectPlan creates a select plan filtering p by pred.
func NewSelectPlan(p Plan, pred *query.Predicate) *SelectPlan {
	return &SelectPlan{p: p, pred: pred}
}

// Open returns a SelectScan over the underlying plan.
func (sp *SelectPlan) Open() (query.Scan, error) {
	s, err := sp.p.Open()
	if err != nil {
		return nil, err
	}
	return query.NewSelectScan(s, sp.pred), nil
}

func (sp *SelectPlan) BlockAccessed() int { return sp.p.BlockAccessed() }

// RecordsOutput passes through the underlying estimate. The original derived this
// from the predicate's reduction factor, which was never implemented.
func (sp *SelectPlan) RecordsOutput() int { return sp.p.RecordsOutput() }

func (sp *SelectPlan) DistinctValues(fldname string) int {
	if _, ok := sp.pred.EquatesWithConstant(fldname); ok {
		return 1
	}
	if fldname2, ok := sp.pred.EquatesWithField(fldname); ok {
		return min(sp.p.DistinctValues(fldname), sp.p.DistinctValues(fldname2))
	}
	return sp.p.DistinctValues(fldname)
}

func (sp *SelectPlan) Schema() *record.Schema { return sp.p.Schema() }

// ProjectPlan restricts the schema of an underlying plan to a field subset.
type ProjectPlan struct {
	p      Plan
	schema *record.Schema
}

// NewProjectPlan creates a project plan exposing only the named fields.
func NewProjectPlan(p Plan, fieldlist []string) *ProjectPlan {
	schema := record.NewSchema()
	for _, fldname := range fieldlist {
		schema.Add(fldname, p.Schema())
	}
	return &ProjectPlan{p: p, schema: schema}
}

// Open returns a ProjectScan over the underlying plan.
func (pp *ProjectPlan) Open() (query.Scan, error) {
	s, err := pp.p.Open()
	if err != nil {
		return nil, err
	}
	return query.NewProjectScan(s, pp.schema.Fields()), nil
}

func (pp *ProjectPlan) BlockAccessed() int          { return pp.p.BlockAccessed() }
func (pp *ProjectPlan) RecordsOutput() int          { return pp.p.RecordsOutput() }
func (pp *ProjectPlan) DistinctValues(f string) int { return pp.p.DistinctValues(f) }
func (pp *ProjectPlan) Schema() *record.Schema      { return pp.schema }

// ProductPlan computes the cartesian product of two plans.
type ProductPlan struct {
	p1, p2 Plan
	schema *record.Schema
}

// NewProductPlan creates a product plan whose schema concatenates both inputs.
func NewProductPlan(p1, p2 Plan) *ProductPlan {
	schema := record.NewSchema()
	schema.AddAll(p1.Schema())
	schema.AddAll(p2.Schema())
	return &ProductPlan{p1: p1, p2: p2, schema: schema}
}

// Open returns a ProductScan over the two underlying plans.
func (pp *ProductPlan) Open() (query.Scan, error) {
	s1, err := pp.p1.Open()
	if err != nil {
		return nil, err
	}
	s2, err := pp.p2.Open()
	if err != nil {
		return nil, err
	}
	return query.NewProductScan(s1, s2)
}

func (pp *ProductPlan) BlockAccessed() int {
	return pp.p1.BlockAccessed() + pp.p1.RecordsOutput()*pp.p2.BlockAccessed()
}

func (pp *ProductPlan) RecordsOutput() int {
	return pp.p1.RecordsOutput() * pp.p2.RecordsOutput()
}

func (pp *ProductPlan) DistinctValues(fldname string) int {
	if pp.p1.Schema().HasField(fldname) {
		return pp.p1.DistinctValues(fldname)
	}
	return pp.p2.DistinctValues(fldname)
}

func (pp *ProductPlan) Schema() *record.Schema { return pp.schema }

var (
	_ Plan = (*TablePlan)(nil)
	_ Plan = (*SelectPlan)(nil)
	_ Plan = (*ProjectPlan)(nil)
	_ Plan = (*ProductPlan)(nil)
)
