package bananaboatdb

import (
	"path/filepath"
	"testing"
)

// runStudents creates a student table and inserts a few rows through the planner.
func seedStudents(t *testing.T, db *SimpleDB) {
	t.Helper()
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	pl := db.Planner()
	if _, err := pl.ExecuteUpdate("create table student (sname varchar(10), gradyear int)", tr); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name string
		year int
	}{
		{"amy", 2024}, {"bob", 2025}, {"cy", 2024}, {"dee", 2026},
	}
	for _, r := range rows {
		cmd := "insert into student (sname, gradyear) values ('" + r.name + "', " + itoa(r.year) + ")"
		if _, err := pl.ExecuteUpdate(cmd, tr); err != nil {
			t.Fatalf("insert %s: %v", r.name, err)
		}
	}
	if err := tr.Commit(); err != nil {
		t.Fatal(err)
	}
}

// countGradYear2024 runs a SELECT and returns the matching student names.
func selectGradYear(t *testing.T, db *SimpleDB, year int) []string {
	t.Helper()
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Commit()
	p, err := db.Planner().CreateQueryPlan("select sname from student where gradyear = "+itoa(year), tr)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var names []string
	for {
		ok, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		name, err := s.GetString("sname")
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func TestEndToEndCreateInsertSelect(t *testing.T) {
	// A non-existent subdirectory so a fresh database is created (an existing dir
	// would be treated as a database to recover).
	db, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	seedStudents(t, db)

	got := selectGradYear(t, db, 2024)
	if len(got) != 2 {
		t.Fatalf("gradyear 2024: got %v, want 2 rows", got)
	}
	set := map[string]bool{got[0]: true, got[1]: true}
	if !set["amy"] || !set["cy"] {
		t.Errorf("gradyear 2024 = %v, want {amy, cy}", got)
	}
}

// selectWhere runs an arbitrary WHERE clause over the student table and returns
// the matching student names.
func selectWhere(t *testing.T, db *SimpleDB, where string) []string {
	t.Helper()
	tr, err := db.NewTx()
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Commit()
	p, err := db.Planner().CreateQueryPlan("select sname from student where "+where, tr)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var names []string
	for {
		ok, err := s.Next()
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			break
		}
		name, err := s.GetString("sname")
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func TestEndToEndComparisonOperators(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	seedStudents(t, db) // amy 2024, bob 2025, cy 2024, dee 2026

	cases := []struct {
		where string
		want  int
	}{
		{"gradyear > 2024", 2},  // bob, dee
		{"gradyear >= 2025", 2}, // bob, dee
		{"gradyear < 2025", 2},  // amy, cy
		{"gradyear <= 2024", 2}, // amy, cy
		{"gradyear <> 2024", 2}, // bob, dee
		{"gradyear != 2026", 3}, // amy, bob, cy
	}
	for _, c := range cases {
		if got := selectWhere(t, db, c.where); len(got) != c.want {
			t.Errorf("where %q: got %v (%d rows), want %d", c.where, got, len(got), c.want)
		}
	}
}

func TestEndToEndPersistsAcrossReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "db") // created fresh on first Open

	db, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	seedStudents(t, db)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	// Reopen the same directory: this triggers recovery and must see the data.
	db2, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()

	got := selectGradYear(t, db2, 2026)
	if len(got) != 1 || got[0] != "dee" {
		t.Errorf("after reopen, gradyear 2026 = %v, want {dee}", got)
	}
}

// itoa renders a non-negative int without importing strconv.
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [20]byte
	pos := len(buf)
	for i > 0 {
		pos--
		buf[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}
