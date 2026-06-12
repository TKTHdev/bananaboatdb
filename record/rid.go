package record

import "fmt"

// RID is a record identifier: a (block number, slot) pair locating a record
// within a single table file. It is a comparable value type.
type RID struct {
	blknum int
	slot   int
}

// NewRID creates a record identifier.
func NewRID(blknum, slot int) RID { return RID{blknum: blknum, slot: slot} }

// BlockNumber returns the block number portion.
func (r RID) BlockNumber() int { return r.blknum }

// Slot returns the slot index portion.
func (r RID) Slot() int { return r.slot }

// Equals reports whether two RIDs refer to the same record.
func (r RID) Equals(other RID) bool { return r == other }

// String returns a human-readable representation.
func (r RID) String() string { return fmt.Sprintf("[%d, %d]", r.blknum, r.slot) }
