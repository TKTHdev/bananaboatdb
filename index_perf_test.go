package bananaboatdb

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// buildPerfDB creates a fresh database with a student table of n rows. When
// withIndex is true, an index on gradyear is created before the rows are
// inserted, so the index is populated as part of the load. gradyear cycles over
// distinctYears values, so each year matches n/distinctYears rows.
func buildPerfDB(t *testing.T, n, distinctYears int, withIndex bool) *SimpleDB {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	pl := db.Planner()
	if _, err := pl.ExecuteUpdate("create table student (sid int, sname varchar(10), gradyear int)", tr); err != nil {
		t.Fatal(err)
	}
	if withIndex {
		if _, err := pl.ExecuteUpdate("create index idx_gy on student (gradyear)", tr); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < n; i++ {
		year := 2000 + i%distinctYears
		cmd := fmt.Sprintf("insert into student (sid, sname, gradyear) values (%d, 's%d', %d)", i, i%1000, year)
		if _, err := pl.ExecuteUpdate(cmd, tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
	return db
}

// countWhereGradyear runs the equality query and returns the number of matching
// rows, exercising whichever plan (full scan or index) the planner chooses.
func countWhereGradyear(t *testing.T, db *SimpleDB, year int) int {
	t.Helper()
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Commit()
	p, err := db.Planner().CreateQueryPlan(
		fmt.Sprintf("select sname from student where gradyear = %d", year), tr)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	count := 0
	for {
		ok, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		count++
	}
	return count
}

// timeQueries runs the equality query iters times and returns the total elapsed.
func timeQueries(t *testing.T, db *SimpleDB, year, iters int) (time.Duration, int) {
	t.Helper()
	rows := 0
	start := time.Now()
	for i := 0; i < iters; i++ {
		rows = countWhereGradyear(t, db, year)
	}
	return time.Since(start), rows
}

// TestIndexPerformance loads identical data into two databases (one with a
// gradyear index, one without) and compares the time to run the same equality
// query. It also asserts both return the same rows, so the index is verified for
// correctness alongside speed.
func TestIndexPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping perf comparison in -short mode")
	}
	const (
		n             = 20000 // total rows
		distinctYears = 200   // so the target year matches n/distinctYears = 100 rows
		targetYear    = 2100
		iters         = 50 // query repetitions per database
	)

	noIdx := buildPerfDB(t, n, distinctYears, false)
	defer noIdx.Close()
	withIdx := buildPerfDB(t, n, distinctYears, true)
	defer withIdx.Close()

	// Correctness: both must return the same number of matching rows.
	noIdxRows := countWhereGradyear(t, noIdx, targetYear)
	withIdxRows := countWhereGradyear(t, withIdx, targetYear)
	if noIdxRows != withIdxRows {
		t.Fatalf("row count mismatch: no-index=%d with-index=%d", noIdxRows, withIdxRows)
	}
	if withIdxRows != n/distinctYears {
		t.Fatalf("unexpected match count %d, want %d", withIdxRows, n/distinctYears)
	}

	noIdxDur, _ := timeQueries(t, noIdx, targetYear, iters)
	withIdxDur, _ := timeQueries(t, withIdx, targetYear, iters)

	perQueryNo := noIdxDur / iters
	perQueryWith := withIdxDur / iters
	speedup := float64(noIdxDur) / float64(withIdxDur)

	t.Logf("rows=%d distinctYears=%d matches=%d iters=%d", n, distinctYears, withIdxRows, iters)
	t.Logf("full scan (no index): %v total, %v/query", noIdxDur, perQueryNo)
	t.Logf("index lookup        : %v total, %v/query", withIdxDur, perQueryWith)
	t.Logf("speedup             : %.1fx", speedup)
}
