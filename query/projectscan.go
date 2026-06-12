package query

import "fmt"

// ProjectScan restricts the visible fields of an underlying scan to a fixed list.
// Accessing a field outside that list returns an error.
type ProjectScan struct {
	s         Scan
	fieldlist []string
}

// NewProjectScan wraps a scan, exposing only the named fields.
func NewProjectScan(s Scan, fieldlist []string) *ProjectScan {
	return &ProjectScan{s: s, fieldlist: fieldlist}
}

// BeforeFirst repositions the underlying scan.
func (ps *ProjectScan) BeforeFirst() error { return ps.s.BeforeFirst() }

// Next advances the underlying scan.
func (ps *ProjectScan) Next() (bool, error) { return ps.s.Next() }

// GetInt returns the integer value of a projected field.
func (ps *ProjectScan) GetInt(fldname string) (int, error) {
	if !ps.HasField(fldname) {
		return 0, fmt.Errorf("field %s not found", fldname)
	}
	return ps.s.GetInt(fldname)
}

// GetString returns the string value of a projected field.
func (ps *ProjectScan) GetString(fldname string) (string, error) {
	if !ps.HasField(fldname) {
		return "", fmt.Errorf("field %s not found", fldname)
	}
	return ps.s.GetString(fldname)
}

// GetVal returns the value of a projected field.
func (ps *ProjectScan) GetVal(fldname string) (Constant, error) {
	if !ps.HasField(fldname) {
		return Constant{}, fmt.Errorf("field %s not found", fldname)
	}
	return ps.s.GetVal(fldname)
}

// HasField reports whether the field is in the projection list.
func (ps *ProjectScan) HasField(fldname string) bool {
	for _, f := range ps.fieldlist {
		if f == fldname {
			return true
		}
	}
	return false
}

// Close closes the underlying scan.
func (ps *ProjectScan) Close() error { return ps.s.Close() }

var _ Scan = (*ProjectScan)(nil)
