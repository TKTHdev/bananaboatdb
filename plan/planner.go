package plan

import (
	"fmt"

	"github.com/TKTHdev/bananaboatdb/metadata"
	"github.com/TKTHdev/bananaboatdb/parse"
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// QueryPlanner translates a parsed query into an executable plan.
type QueryPlanner interface {
	CreatePlan(data *parse.QueryData, t *tx.Transaction) (Plan, error)
}

// UpdatePlanner executes parsed update and DDL statements, returning rows affected.
type UpdatePlanner interface {
	ExecuteInsert(data *parse.InsertData, t *tx.Transaction) (int, error)
	ExecuteDelete(data *parse.DeleteData, t *tx.Transaction) (int, error)
	ExecuteModify(data *parse.ModifyData, t *tx.Transaction) (int, error)
	ExecuteCreateTable(data *parse.CreateTableData, t *tx.Transaction) (int, error)
	ExecuteCreateView(data *parse.CreateViewData, t *tx.Transaction) (int, error)
	ExecuteCreateIndex(data *parse.CreateIndexData, t *tx.Transaction) (int, error)
}

// BasicQueryPlanner is a naive query planner: product of all table plans, then a
// select for the predicate, then a projection over the select list.
type BasicQueryPlanner struct {
	mdm *metadata.MetadataMgr
}

// NewBasicQueryPlanner creates a query planner backed by the metadata manager.
func NewBasicQueryPlanner(mdm *metadata.MetadataMgr) *BasicQueryPlanner {
	return &BasicQueryPlanner{mdm: mdm}
}

// CreatePlan builds a plan for the parsed query.
func (qp *BasicQueryPlanner) CreatePlan(data *parse.QueryData, t *tx.Transaction) (Plan, error) {
	// Step 1: a plan for each table or view referenced.
	var plans []Plan
	for _, tblname := range data.Tables() {
		viewdef, ok, err := qp.mdm.GetViewDef(tblname, t)
		if err != nil {
			return nil, err
		}
		if ok {
			viewdata, err := parse.NewParser(viewdef).Query()
			if err != nil {
				return nil, err
			}
			vp, err := qp.CreatePlan(viewdata, t)
			if err != nil {
				return nil, err
			}
			plans = append(plans, vp)
		} else {
			tp, err := NewTablePlan(tblname, t, qp.mdm)
			if err != nil {
				return nil, err
			}
			plans = append(plans, tp)
		}
	}

	// Step 2: product of all table plans.
	p := plans[0]
	for _, next := range plans[1:] {
		p = NewProductPlan(p, next)
	}

	// Step 3: selection for the predicate.
	p = NewSelectPlan(p, data.Pred())

	// Step 4: projection on the select list.
	return NewProjectPlan(p, data.Fields()), nil
}

// BasicUpdatePlanner is a straightforward update planner.
type BasicUpdatePlanner struct {
	mdm *metadata.MetadataMgr
}

// NewBasicUpdatePlanner creates an update planner backed by the metadata manager.
func NewBasicUpdatePlanner(mdm *metadata.MetadataMgr) *BasicUpdatePlanner {
	return &BasicUpdatePlanner{mdm: mdm}
}

// ExecuteDelete deletes rows matching the predicate and returns the count.
func (up *BasicUpdatePlanner) ExecuteDelete(data *parse.DeleteData, t *tx.Transaction) (int, error) {
	tp, err := NewTablePlan(data.TableName(), t, up.mdm)
	if err != nil {
		return 0, err
	}
	s, err := NewSelectPlan(tp, data.Pred()).Open()
	if err != nil {
		return 0, err
	}
	us := s.(query.UpdateScan)
	count := 0
	for {
		ok, err := us.Next()
		if err != nil {
			return 0, err
		}
		if !ok {
			break
		}
		if err := us.Delete(); err != nil {
			return 0, err
		}
		count++
	}
	if err := us.Close(); err != nil {
		return 0, err
	}
	return count, nil
}

// ExecuteModify updates rows matching the predicate and returns the count.
func (up *BasicUpdatePlanner) ExecuteModify(data *parse.ModifyData, t *tx.Transaction) (int, error) {
	tp, err := NewTablePlan(data.TableName(), t, up.mdm)
	if err != nil {
		return 0, err
	}
	s, err := NewSelectPlan(tp, data.Pred()).Open()
	if err != nil {
		return 0, err
	}
	us := s.(query.UpdateScan)
	count := 0
	for {
		ok, err := us.Next()
		if err != nil {
			return 0, err
		}
		if !ok {
			break
		}
		val, err := data.NewValue().Evaluate(us)
		if err != nil {
			return 0, err
		}
		if err := us.SetVal(data.TargetField(), val); err != nil {
			return 0, err
		}
		count++
	}
	if err := us.Close(); err != nil {
		return 0, err
	}
	return count, nil
}

// ExecuteInsert inserts one row and returns 1.
func (up *BasicUpdatePlanner) ExecuteInsert(data *parse.InsertData, t *tx.Transaction) (int, error) {
	tp, err := NewTablePlan(data.TableName(), t, up.mdm)
	if err != nil {
		return 0, err
	}
	s, err := tp.Open()
	if err != nil {
		return 0, err
	}
	us := s.(query.UpdateScan)
	if err := us.Insert(); err != nil {
		return 0, err
	}
	vals := data.Vals()
	for i, fldname := range data.Fields() {
		if err := us.SetVal(fldname, vals[i]); err != nil {
			return 0, err
		}
	}
	if err := us.Close(); err != nil {
		return 0, err
	}
	return 1, nil
}

// ExecuteCreateTable creates a table (DDL; affects no rows).
func (up *BasicUpdatePlanner) ExecuteCreateTable(data *parse.CreateTableData, t *tx.Transaction) (int, error) {
	return 0, up.mdm.CreateTable(data.TableName(), data.NewSchema(), t)
}

// ExecuteCreateView creates a view (DDL; affects no rows).
func (up *BasicUpdatePlanner) ExecuteCreateView(data *parse.CreateViewData, t *tx.Transaction) (int, error) {
	return 0, up.mdm.CreateView(data.ViewName(), data.ViewDef(), t)
}

// ExecuteCreateIndex creates an index (DDL; affects no rows).
func (up *BasicUpdatePlanner) ExecuteCreateIndex(data *parse.CreateIndexData, t *tx.Transaction) (int, error) {
	return 0, up.mdm.CreateIndex(data.IndexName(), data.TableName(), data.FieldName(), t)
}

// Planner is the front-end facade: it parses SQL and dispatches to the query or
// update planner.
type Planner struct {
	qplanner QueryPlanner
	uplanner UpdatePlanner
}

// NewPlanner creates a planner from the given query and update planners.
func NewPlanner(qp QueryPlanner, up UpdatePlanner) *Planner {
	return &Planner{qplanner: qp, uplanner: up}
}

// CreateQueryPlan parses a SELECT statement and returns its plan.
func (pl *Planner) CreateQueryPlan(qry string, t *tx.Transaction) (Plan, error) {
	data, err := parse.NewParser(qry).Query()
	if err != nil {
		return nil, err
	}
	return pl.qplanner.CreatePlan(data, t)
}

// ExecuteUpdate parses and executes a non-query statement, returning rows affected.
func (pl *Planner) ExecuteUpdate(cmd string, t *tx.Transaction) (int, error) {
	obj, err := parse.NewParser(cmd).UpdateCmd()
	if err != nil {
		return 0, err
	}
	switch d := obj.(type) {
	case *parse.InsertData:
		return pl.uplanner.ExecuteInsert(d, t)
	case *parse.DeleteData:
		return pl.uplanner.ExecuteDelete(d, t)
	case *parse.ModifyData:
		return pl.uplanner.ExecuteModify(d, t)
	case *parse.CreateTableData:
		return pl.uplanner.ExecuteCreateTable(d, t)
	case *parse.CreateViewData:
		return pl.uplanner.ExecuteCreateView(d, t)
	case *parse.CreateIndexData:
		return pl.uplanner.ExecuteCreateIndex(d, t)
	default:
		return 0, fmt.Errorf("plan: unknown update command %T", obj)
	}
}

var (
	_ QueryPlanner  = (*BasicQueryPlanner)(nil)
	_ UpdatePlanner = (*BasicUpdatePlanner)(nil)
)
