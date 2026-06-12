// Package bananaboatdb is the top-level facade for the database engine. It wires
// the file, log, buffer, metadata, and planner subsystems against a directory on
// disk: on startup it runs recovery if the directory holds an existing database,
// or initializes a fresh one if it does not.
package bananaboatdb

import (
	"fmt"

	"github.com/TKTHdev/bananaboatdb/buffer"
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/log"
	"github.com/TKTHdev/bananaboatdb/metadata"
	"github.com/TKTHdev/bananaboatdb/plan"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// Defaults used when explicit sizes are not supplied.
const (
	// DefaultBlockSize is the page size, in bytes.
	DefaultBlockSize = 400
	// DefaultBufferSize is the number of buffers in the pool.
	DefaultBufferSize = 8
	// LogFileName is the on-disk write-ahead log file name.
	LogFileName = "simpledb.log"
)

func init() {
	// Mirror the original Console.WriteLine transaction diagnostics.
	tx.Logf = func(format string, a ...interface{}) { fmt.Printf(format+"\n", a...) }
}

// SimpleDB is the engine facade, owning the file, log, buffer, metadata, and
// planner subsystems for a single database directory.
type SimpleDB struct {
	fm      *file.FileMgr
	lm      *log.LogMgr
	bm      *buffer.Mgr
	mdm     *metadata.MetadataMgr
	planner *plan.Planner
}

// Open opens (or creates) the database in the given directory using default sizes.
func Open(dirname string) (*SimpleDB, error) {
	return OpenWith(dirname, DefaultBlockSize, DefaultBufferSize)
}

// OpenWith opens (or creates) the database in the given directory using the
// supplied block size and buffer-pool size. A new directory initializes a fresh
// database; an existing one is recovered.
func OpenWith(dirname string, blocksize, buffsize int) (*SimpleDB, error) {
	fm, err := file.NewFileMgr(dirname, blocksize)
	if err != nil {
		return nil, err
	}
	lm, err := log.NewLogMgr(fm, LogFileName)
	if err != nil {
		return nil, err
	}
	bm := buffer.NewBufferMgr(fm, lm, buffsize)

	t, err := tx.NewTransaction(fm, lm, bm)
	if err != nil {
		return nil, err
	}
	isNew := fm.IsNew()
	if isNew {
		fmt.Println("creating new database")
	} else {
		fmt.Println("recovering existing database")
		if err := t.Recover(); err != nil {
			return nil, err
		}
	}
	mdm, err := metadata.NewMetadataMgr(isNew, t)
	if err != nil {
		return nil, err
	}
	planner := plan.NewPlanner(plan.NewBasicQueryPlanner(mdm), plan.NewBasicUpdatePlanner(mdm))
	if err := t.Commit(); err != nil {
		return nil, err
	}

	return &SimpleDB{fm: fm, lm: lm, bm: bm, mdm: mdm, planner: planner}, nil
}

// NewTx starts and returns a new transaction bound to this database.
func (db *SimpleDB) NewTx() (*tx.Transaction, error) {
	return tx.NewTransaction(db.fm, db.lm, db.bm)
}

// MetadataMgr returns the metadata manager (tables, views, indexes, statistics).
func (db *SimpleDB) MetadataMgr() *metadata.MetadataMgr { return db.mdm }

// Planner returns the planner used to compile SQL into executable plans.
func (db *SimpleDB) Planner() *plan.Planner { return db.planner }

// FileMgr returns the file manager handling raw block-level I/O.
func (db *SimpleDB) FileMgr() *file.FileMgr { return db.fm }

// LogMgr returns the log manager owning the write-ahead log.
func (db *SimpleDB) LogMgr() *log.LogMgr { return db.lm }

// BufferMgr returns the buffer manager owning the in-memory buffer pool.
func (db *SimpleDB) BufferMgr() *buffer.Mgr { return db.bm }

// Close closes the underlying file handles.
func (db *SimpleDB) Close() error { return db.fm.Close() }
