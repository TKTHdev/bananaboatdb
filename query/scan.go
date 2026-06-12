// Package query implements relational scans and predicates. Scans are composable
// iterators over rows (table, select, project, product); predicates are
// conjunctions of equality terms over expressions. TableScan lives here (rather
// than in record) so that the scan interface, predicates, and the concrete scans
// form a single acyclic package.
package query

import "github.com/TKTHdev/bananaboatdb/record"

// Scan is a read-only iterator over a relation, exposing one row at a time.
type Scan interface {
	// BeforeFirst resets the scan so the next Next returns the first row.
	BeforeFirst() error
	// Next advances to the next row, returning false when exhausted.
	Next() (bool, error)
	// GetInt returns the integer value of the named field in the current row.
	GetInt(fldname string) (int, error)
	// GetString returns the string value of the named field in the current row.
	GetString(fldname string) (string, error)
	// GetVal returns the named field's value as a Constant.
	GetVal(fldname string) (Constant, error)
	// HasField reports whether the scan exposes the named field.
	HasField(fldname string) bool
	// Close releases any pinned blocks or other resources.
	Close() error
}

// UpdateScan extends Scan with the ability to modify the underlying relation.
type UpdateScan interface {
	Scan
	SetInt(fldname string, val int) error
	SetString(fldname string, val string) error
	SetVal(fldname string, val Constant) error
	Insert() error
	Delete() error
	GetRid() record.RID
	MoveToRid(rid record.RID) error
}
