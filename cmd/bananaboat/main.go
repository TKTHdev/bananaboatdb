// Command bananaboat is a minimal SQL REPL for BananaboatDB. It opens (or
// creates) a database directory and executes SQL read from stdin: lines
// beginning with "select" are run as queries and their rows printed; any other
// statement (insert/update/delete/create) is executed and its affected-row count
// reported. Each statement runs in its own transaction.
//
// Usage:
//
//	bananaboat [-d dir]            # interactive, reads SQL from the terminal
//	echo "select a from t" | bananaboat -d ./data
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	bananaboatdb "github.com/TKTHdev/bananaboatdb"
	"github.com/TKTHdev/bananaboatdb/tx"
)

func main() {
	dir := flag.String("d", "./bananaboat-data", "database directory")
	flag.Parse()

	// Quiet the per-transaction diagnostics so REPL output stays readable.
	tx.Logf = func(string, ...interface{}) {}

	db, err := bananaboatdb.Open(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "open:", err)
		os.Exit(1)
	}
	defer db.Close()

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
	fmt.Printf("BananaboatDB — database %q. Enter SQL (one statement per line), Ctrl-D to quit.\n", *dir)
	prompt(true)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(sc.Text()), ";"))
		if line == "" || strings.HasPrefix(line, "--") {
			prompt(true)
			continue
		}
		if err := run(db, line); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		prompt(true)
	}
	if err := sc.Err(); err != nil {
		fmt.Fprintln(os.Stderr, "input:", err)
	}
}

func prompt(show bool) {
	if show {
		fmt.Print("sql> ")
	}
}

func run(db *bananaboatdb.SimpleDB, sql string) error {
	if strings.HasPrefix(strings.ToLower(sql), "select") {
		return runQuery(db, sql)
	}
	return runUpdate(db, sql)
}

func runQuery(db *bananaboatdb.SimpleDB, sql string) error {
	t, err := db.NewTx()
	if err != nil {
		return err
	}
	p, err := db.Planner().CreateQueryPlan(sql, t)
	if err != nil {
		t.Rollback()
		return err
	}
	s, err := p.Open()
	if err != nil {
		t.Rollback()
		return err
	}
	fields := p.Schema().Fields()
	fmt.Println(strings.Join(fields, "\t"))

	rows := 0
	for {
		ok, err := s.Next()
		if err != nil {
			s.Close()
			t.Rollback()
			return err
		}
		if !ok {
			break
		}
		cells := make([]string, len(fields))
		for i, f := range fields {
			v, err := s.GetVal(f)
			if err != nil {
				s.Close()
				t.Rollback()
				return err
			}
			cells[i] = v.String()
		}
		fmt.Println(strings.Join(cells, "\t"))
		rows++
	}
	s.Close()
	fmt.Printf("(%d row(s))\n", rows)
	return t.Commit()
}

func runUpdate(db *bananaboatdb.SimpleDB, sql string) error {
	t, err := db.NewTx()
	if err != nil {
		return err
	}
	n, err := db.Planner().ExecuteUpdate(sql, t)
	if err != nil {
		t.Rollback()
		return err
	}
	fmt.Printf("OK (%d row(s) affected)\n", n)
	return t.Commit()
}
