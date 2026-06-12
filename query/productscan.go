package query

// ProductScan computes the cartesian product of two scans via a nested loop:
// the right (inner) scan is iterated fully for each row of the left (outer) scan.
type ProductScan struct {
	s1, s2 Scan
}

// NewProductScan builds a product scan and positions the outer scan on its first
// row so Next can begin advancing the inner scan.
func NewProductScan(s1, s2 Scan) (*ProductScan, error) {
	ps := &ProductScan{s1: s1, s2: s2}
	if _, err := ps.s1.Next(); err != nil {
		return nil, err
	}
	return ps, nil
}

// BeforeFirst repositions both scans, leaving the outer scan on its first row.
func (ps *ProductScan) BeforeFirst() error {
	if err := ps.s1.BeforeFirst(); err != nil {
		return err
	}
	if _, err := ps.s1.Next(); err != nil {
		return err
	}
	return ps.s2.BeforeFirst()
}

// Next advances the inner scan, rewinding it and advancing the outer scan when
// the inner is exhausted.
func (ps *ProductScan) Next() (bool, error) {
	ok, err := ps.s2.Next()
	if err != nil {
		return false, err
	}
	if ok {
		return true, nil
	}
	if err := ps.s2.BeforeFirst(); err != nil {
		return false, err
	}
	ok2, err := ps.s2.Next()
	if err != nil {
		return false, err
	}
	if !ok2 {
		return false, nil
	}
	return ps.s1.Next()
}

// GetInt returns the integer value of the field from whichever scan has it.
func (ps *ProductScan) GetInt(fldname string) (int, error) {
	if ps.s1.HasField(fldname) {
		return ps.s1.GetInt(fldname)
	}
	return ps.s2.GetInt(fldname)
}

// GetString returns the string value of the field from whichever scan has it.
func (ps *ProductScan) GetString(fldname string) (string, error) {
	if ps.s1.HasField(fldname) {
		return ps.s1.GetString(fldname)
	}
	return ps.s2.GetString(fldname)
}

// GetVal returns the value of the field from whichever scan has it.
func (ps *ProductScan) GetVal(fldname string) (Constant, error) {
	if ps.s1.HasField(fldname) {
		return ps.s1.GetVal(fldname)
	}
	return ps.s2.GetVal(fldname)
}

// HasField reports whether either scan has the field.
func (ps *ProductScan) HasField(fldname string) bool {
	return ps.s1.HasField(fldname) || ps.s2.HasField(fldname)
}

// Close closes both scans.
func (ps *ProductScan) Close() error {
	if err := ps.s1.Close(); err != nil {
		return err
	}
	return ps.s2.Close()
}

var _ Scan = (*ProductScan)(nil)
