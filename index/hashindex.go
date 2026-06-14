package index

import (
	"strconv"

	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// numBuckets is the fixed number of buckets in the static hash index. Each
// bucket is stored in its own table file named idxname + bucket number.
const numBuckets = 100

// HashIndex is a static hash index. It distributes index entries across a fixed
// number of buckets by hashing the data value; each bucket is a regular table
// file scanned with a TableScan, so the index inherits logging, locking, and
// recovery.
type HashIndex struct {
	tx        *tx.Transaction
	idxname   string
	layout    *record.Layout
	searchkey query.Constant
	ts        *query.TableScan
}

// NewHashIndex creates a hash index named idxname whose entries use the given
// index-record layout. No bucket file is opened until BeforeFirst is called.
func NewHashIndex(t *tx.Transaction, idxname string, layout *record.Layout) *HashIndex {
	return &HashIndex{tx: t, idxname: idxname, layout: layout}
}

// BeforeFirst positions the index at the bucket for searchkey, ready to iterate
// the entries whose data value equals searchkey.
func (hi *HashIndex) BeforeFirst(searchkey query.Constant) error {
	if err := hi.Close(); err != nil {
		return err
	}
	hi.searchkey = searchkey
	bucket := bucketIndex(searchkey)
	bucketName := hi.idxname + strconv.Itoa(bucket)
	ts, err := query.NewTableScan(hi.tx, bucketName, hi.layout)
	if err != nil {
		return err
	}
	hi.ts = ts
	return nil
}

// Next advances to the next entry in the current bucket whose data value equals
// the search key, returning false when the bucket is exhausted.
func (hi *HashIndex) Next() (bool, error) {
	for {
		ok, err := hi.ts.Next()
		if err != nil {
			return false, err
		}
		if !ok {
			return false, nil
		}
		val, err := hi.ts.GetVal("dataval")
		if err != nil {
			return false, err
		}
		if val.Equals(hi.searchkey) {
			return true, nil
		}
	}
}

// GetDataRid returns the RID stored in the current index entry.
func (hi *HashIndex) GetDataRid() (record.RID, error) {
	block, err := hi.ts.GetInt("block")
	if err != nil {
		return record.RID{}, err
	}
	id, err := hi.ts.GetInt("id")
	if err != nil {
		return record.RID{}, err
	}
	return record.NewRID(block, id), nil
}

// Insert adds an index entry mapping val to rid in the appropriate bucket.
func (hi *HashIndex) Insert(val query.Constant, rid record.RID) error {
	if err := hi.BeforeFirst(val); err != nil {
		return err
	}
	if err := hi.ts.Insert(); err != nil {
		return err
	}
	if err := hi.ts.SetInt("block", rid.BlockNumber()); err != nil {
		return err
	}
	if err := hi.ts.SetInt("id", rid.Slot()); err != nil {
		return err
	}
	return hi.ts.SetVal("dataval", val)
}

// Delete removes the index entry mapping val to rid.
func (hi *HashIndex) Delete(val query.Constant, rid record.RID) error {
	if err := hi.BeforeFirst(val); err != nil {
		return err
	}
	for {
		ok, err := hi.Next()
		if err != nil {
			return err
		}
		if !ok {
			return nil
		}
		cur, err := hi.GetDataRid()
		if err != nil {
			return err
		}
		if cur.Equals(rid) {
			return hi.ts.Delete()
		}
	}
}

// Close releases the currently open bucket scan, if any.
func (hi *HashIndex) Close() error {
	if hi.ts != nil {
		err := hi.ts.Close()
		hi.ts = nil
		return err
	}
	return nil
}

// hashCode returns a hash of the constant: an int constant hashes to its value;
// a string folds its runes with the classic 31-multiplier polynomial hash.
func hashCode(c query.Constant) int {
	if c.IsInt() {
		return c.AsInt()
	}
	h := 0
	for _, r := range c.AsString() {
		h = 31*h + int(r)
	}
	return h
}

// bucketIndex maps a search key to a bucket in [0, numBuckets), guarding against
// negative hash codes.
func bucketIndex(searchkey query.Constant) int {
	return ((hashCode(searchkey) % numBuckets) + numBuckets) % numBuckets
}

var _ Index = (*HashIndex)(nil)
