package parse

import (
	"strings"

	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
)

// QueryData is a parsed SELECT statement.
type QueryData struct {
	fields []string
	tables []string
	pred   *query.Predicate
}

// NewQueryData creates a parsed query.
func NewQueryData(fields, tables []string, pred *query.Predicate) *QueryData {
	return &QueryData{fields: fields, tables: tables, pred: pred}
}

// Fields returns the projected field names.
func (q *QueryData) Fields() []string { return q.fields }

// Tables returns the queried table names.
func (q *QueryData) Tables() []string { return q.tables }

// Pred returns the WHERE predicate.
func (q *QueryData) Pred() *query.Predicate { return q.pred }

// String renders the query back to SQL (used as a view definition).
func (q *QueryData) String() string {
	var b strings.Builder
	b.WriteString("select ")
	b.WriteString(strings.Join(q.fields, ", "))
	b.WriteString(" from ")
	b.WriteString(strings.Join(q.tables, ", "))
	if pred := q.pred.String(); pred != "" {
		b.WriteString(" where ")
		b.WriteString(pred)
	}
	return b.String()
}

// InsertData is a parsed INSERT statement.
type InsertData struct {
	tblname string
	flds    []string
	vals    []query.Constant
}

// NewInsertData creates a parsed insert.
func NewInsertData(tblname string, flds []string, vals []query.Constant) *InsertData {
	return &InsertData{tblname: tblname, flds: flds, vals: vals}
}

// TableName returns the target table.
func (d *InsertData) TableName() string { return d.tblname }

// Fields returns the target field names.
func (d *InsertData) Fields() []string { return d.flds }

// Vals returns the values to insert.
func (d *InsertData) Vals() []query.Constant { return d.vals }

// DeleteData is a parsed DELETE statement.
type DeleteData struct {
	tblname string
	pred    *query.Predicate
}

// NewDeleteData creates a parsed delete.
func NewDeleteData(tblname string, pred *query.Predicate) *DeleteData {
	return &DeleteData{tblname: tblname, pred: pred}
}

// TableName returns the target table.
func (d *DeleteData) TableName() string { return d.tblname }

// Pred returns the WHERE predicate.
func (d *DeleteData) Pred() *query.Predicate { return d.pred }

// ModifyData is a parsed UPDATE statement.
type ModifyData struct {
	tblname string
	fldname string
	newval  *query.Expression
	pred    *query.Predicate
}

// NewModifyData creates a parsed update.
func NewModifyData(tblname, fldname string, newval *query.Expression, pred *query.Predicate) *ModifyData {
	return &ModifyData{tblname: tblname, fldname: fldname, newval: newval, pred: pred}
}

// TableName returns the target table.
func (d *ModifyData) TableName() string { return d.tblname }

// TargetField returns the field being assigned.
func (d *ModifyData) TargetField() string { return d.fldname }

// NewValue returns the assigned expression.
func (d *ModifyData) NewValue() *query.Expression { return d.newval }

// Pred returns the WHERE predicate.
func (d *ModifyData) Pred() *query.Predicate { return d.pred }

// CreateTableData is a parsed CREATE TABLE statement.
type CreateTableData struct {
	tblname string
	sch     *record.Schema
}

// NewCreateTableData creates a parsed create-table.
func NewCreateTableData(tblname string, sch *record.Schema) *CreateTableData {
	return &CreateTableData{tblname: tblname, sch: sch}
}

// TableName returns the table name.
func (d *CreateTableData) TableName() string { return d.tblname }

// NewSchema returns the table schema.
func (d *CreateTableData) NewSchema() *record.Schema { return d.sch }

// CreateViewData is a parsed CREATE VIEW statement.
type CreateViewData struct {
	viewname string
	qrydata  *QueryData
}

// NewCreateViewData creates a parsed create-view.
func NewCreateViewData(viewname string, qrydata *QueryData) *CreateViewData {
	return &CreateViewData{viewname: viewname, qrydata: qrydata}
}

// ViewName returns the view name.
func (d *CreateViewData) ViewName() string { return d.viewname }

// ViewDef returns the SQL text defining the view.
func (d *CreateViewData) ViewDef() string { return d.qrydata.String() }

// CreateIndexData is a parsed CREATE INDEX statement.
type CreateIndexData struct {
	idxname string
	tblname string
	fldname string
}

// NewCreateIndexData creates a parsed create-index.
func NewCreateIndexData(idxname, tblname, fldname string) *CreateIndexData {
	return &CreateIndexData{idxname: idxname, tblname: tblname, fldname: fldname}
}

// IndexName returns the index name.
func (d *CreateIndexData) IndexName() string { return d.idxname }

// TableName returns the indexed table.
func (d *CreateIndexData) TableName() string { return d.tblname }

// FieldName returns the indexed field.
func (d *CreateIndexData) FieldName() string { return d.fldname }
