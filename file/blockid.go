// Package file provides block-level file I/O for the database engine. A file is
// treated as a sequence of fixed-size blocks, and a Page gives typed read/write
// access to the bytes of a single block held in memory.
package file

import "fmt"

// BlockID identifies a specific block within a file by its filename and block
// number. It is a comparable value type, so it can be used directly as a map key.
type BlockID struct {
	filename string
	blknum   int
}

// NewBlockID creates a new block identifier for the given file name and
// zero-based block number.
func NewBlockID(filename string, blknum int) BlockID {
	return BlockID{filename: filename, blknum: blknum}
}

// FileName returns the name of the file where the block resides.
func (b BlockID) FileName() string { return b.filename }

// Number returns the zero-based block number within the file.
func (b BlockID) Number() int { return b.blknum }

// Equals reports whether two block identifiers refer to the same block.
func (b BlockID) Equals(other BlockID) bool { return b == other }

// String returns a human-readable representation of the block.
func (b BlockID) String() string {
	return fmt.Sprintf("[file%s, block %d] ", b.filename, b.blknum)
}
