package metadata

// StatInfo is a statistical summary of a table used by the planner to estimate
// access cost: the number of blocks it occupies and the number of records it holds.
type StatInfo struct {
	numBlocks int
	numRecs   int
}

// NewStatInfo creates a StatInfo with the given block and record counts.
func NewStatInfo(numblocks, numrecs int) *StatInfo {
	return &StatInfo{numBlocks: numblocks, numRecs: numrecs}
}

// BlocksAccessed returns the estimated number of blocks the table occupies.
func (s *StatInfo) BlocksAccessed() int { return s.numBlocks }

// RecordsOutput returns the estimated number of records the table contains.
func (s *StatInfo) RecordsOutput() int { return s.numRecs }

// DistinctValues returns a rough estimate of the number of distinct values in a
// field. Like the original, it ignores per-field statistics and returns
// 1 + numRecs/3.
func (s *StatInfo) DistinctValues(string) int {
	return 1 + s.numRecs/3
}
