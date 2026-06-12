package query

import "github.com/TKTHdev/bananaboatdb/record"

// SelectScan filters rows from an underlying scan, keeping only those that
// satisfy the predicate. The underlying scan is assumed to be updatable; update
// methods delegate to it after a runtime cast to UpdateScan.
type SelectScan struct {
	s    Scan
	pred *Predicate
}

// NewSelectScan wraps a scan with a predicate filter.
func NewSelectScan(s Scan, p *Predicate) *SelectScan { return &SelectScan{s: s, pred: p} }

// BeforeFirst repositions the underlying scan.
func (ss *SelectScan) BeforeFirst() error { return ss.s.BeforeFirst() }

// Next advances to the next row satisfying the predicate.
func (ss *SelectScan) Next() (bool, error) {
	for {
		ok, err := ss.s.Next()
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
		sat, err := ss.pred.IsSatisfied(ss.s)
		if err != nil {
			return false, err
		}
		if sat {
			return true, nil
		}
	}
}

// GetInt returns the integer value of the field in the current row.
func (ss *SelectScan) GetInt(fldname string) (int, error) { return ss.s.GetInt(fldname) }

// GetString returns the string value of the field in the current row.
func (ss *SelectScan) GetString(fldname string) (string, error) { return ss.s.GetString(fldname) }

// GetVal returns the value of the field in the current row.
func (ss *SelectScan) GetVal(fldname string) (Constant, error) { return ss.s.GetVal(fldname) }

// HasField reports whether the underlying scan has the field.
func (ss *SelectScan) HasField(fldname string) bool { return ss.s.HasField(fldname) }

// Close closes the underlying scan.
func (ss *SelectScan) Close() error { return ss.s.Close() }

// us returns the underlying scan as an UpdateScan. Like the C# original, this
// assumes the underlying scan is updatable.
func (ss *SelectScan) us() UpdateScan { return ss.s.(UpdateScan) }

// SetInt stores an integer in the field of the current row.
func (ss *SelectScan) SetInt(fldname string, val int) error { return ss.us().SetInt(fldname, val) }

// SetString stores a string in the field of the current row.
func (ss *SelectScan) SetString(fldname string, val string) error {
	return ss.us().SetString(fldname, val)
}

// SetVal stores a typed value in the field of the current row.
func (ss *SelectScan) SetVal(fldname string, val Constant) error {
	return ss.us().SetVal(fldname, val)
}

// Insert inserts a new row in the underlying scan.
func (ss *SelectScan) Insert() error { return ss.us().Insert() }

// Delete deletes the current row.
func (ss *SelectScan) Delete() error { return ss.us().Delete() }

// GetRid returns the record identifier of the current row.
func (ss *SelectScan) GetRid() record.RID { return ss.us().GetRid() }

// MoveToRid positions the underlying scan on the given record.
func (ss *SelectScan) MoveToRid(rid record.RID) error { return ss.us().MoveToRid(rid) }

var _ UpdateScan = (*SelectScan)(nil)
