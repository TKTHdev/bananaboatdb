// Package index implements value-to-RID indexes for the database.
//
// Each index is itself stored in an ordinary table file: an index over a
// column maps a data value to the record identifiers (RIDs) of the rows that
// contain it, and those mappings are kept as records in a regular table. By
// reusing the table machinery, indexes automatically inherit the engine's
// logging, locking, and recovery guarantees rather than reimplementing them.
//
// The index-record layout always has three fields: int "block" and int "id"
// (together the indexed row's RID) plus "dataval" (the indexed column's value,
// int or string). That layout is built by the metadata package and passed in.
package index

import (
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
)

// Index is a lookup structure mapping a data value to the RIDs of the rows
// holding that value. A typical read positions the index with BeforeFirst on a
// search key, then iterates the matching entries with Next/GetDataRid.
type Index interface {
	// BeforeFirst positions the index before the first entry whose data value
	// equals searchkey, so the next Next returns that entry.
	BeforeFirst(searchkey query.Constant) error
	// Next advances to the next index entry matching the search key, returning
	// false when no further matches remain.
	Next() (bool, error)
	// GetDataRid returns the RID stored in the current index entry.
	GetDataRid() (record.RID, error)
	// Insert adds an index entry mapping val to rid.
	Insert(val query.Constant, rid record.RID) error
	// Delete removes the index entry mapping val to rid.
	Delete(val query.Constant, rid record.RID) error
	// Close releases any resources held by the index.
	Close() error
}
