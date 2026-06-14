package index

import "github.com/TKTHdev/bananaboatdb/query"

// IndexSelectScan is a scan that returns exactly the rows of a table whose
// indexed column equals a constant. It drives a table scan from index lookups:
// the index yields matching RIDs and the table scan is repositioned onto each.
type IndexSelectScan struct {
	ts  *query.TableScan
	idx Index
	val query.Constant
}

// NewIndexSelectScan creates an index-select scan over table scan ts, using idx
// to find rows whose indexed value equals val. The index is positioned before
// the first matching entry.
func NewIndexSelectScan(ts *query.TableScan, idx Index, val query.Constant) (*IndexSelectScan, error) {
	if err := idx.BeforeFirst(val); err != nil {
		return nil, err
	}
	return &IndexSelectScan{ts: ts, idx: idx, val: val}, nil
}

// BeforeFirst repositions the index before the first matching entry.
func (s *IndexSelectScan) BeforeFirst() error { return s.idx.BeforeFirst(s.val) }

// Next advances the index to the next matching entry and repositions the table
// scan onto that entry's RID, returning false when no matches remain.
func (s *IndexSelectScan) Next() (bool, error) {
	ok, err := s.idx.Next()
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	rid, err := s.idx.GetDataRid()
	if err != nil {
		return false, err
	}
	if err := s.ts.MoveToRid(rid); err != nil {
		return false, err
	}
	return true, nil
}

// GetInt returns the integer value of the field in the current data row.
func (s *IndexSelectScan) GetInt(fldname string) (int, error) { return s.ts.GetInt(fldname) }

// GetString returns the string value of the field in the current data row.
func (s *IndexSelectScan) GetString(fldname string) (string, error) { return s.ts.GetString(fldname) }

// GetVal returns the value of the field in the current data row.
func (s *IndexSelectScan) GetVal(fldname string) (query.Constant, error) { return s.ts.GetVal(fldname) }

// HasField reports whether the data row has the named field.
func (s *IndexSelectScan) HasField(fldname string) bool { return s.ts.HasField(fldname) }

// Close closes both the index and the underlying table scan.
func (s *IndexSelectScan) Close() error {
	if err := s.idx.Close(); err != nil {
		return err
	}
	return s.ts.Close()
}

var _ query.Scan = (*IndexSelectScan)(nil)
