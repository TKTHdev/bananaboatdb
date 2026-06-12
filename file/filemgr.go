package file

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Stats holds accumulated I/O counters for a FileMgr.
type Stats struct {
	Written  int
	Read     int
	Appended int
}

// FileMgr manages read, write, and append operations on block-level database
// files. Each file is treated as a sequence of fixed-size blocks.
type FileMgr struct {
	dbDir     string
	blockSize int
	isNew     bool

	mu        sync.Mutex // guards block I/O operations
	openMu    sync.Mutex // guards the open-file cache
	openFiles map[string]*os.File

	stats Stats
}

// NewFileMgr creates a file manager for the given database directory. If the
// directory does not exist it is created and the database is marked as new. Any
// leftover temporary files (prefixed with "temp") are deleted on startup.
func NewFileMgr(dbDir string, blocksize int) (*FileMgr, error) {
	fm := &FileMgr{
		dbDir:     dbDir,
		blockSize: blocksize,
		openFiles: make(map[string]*os.File),
	}

	info, err := os.Stat(dbDir)
	fm.isNew = os.IsNotExist(err)
	if fm.isNew {
		if err := os.MkdirAll(dbDir, 0o755); err != nil {
			return nil, fmt.Errorf("cannot create db directory %s: %w", dbDir, err)
		}
	} else if err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dbDir)
	}

	entries, err := os.ReadDir(dbDir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "temp") {
			_ = os.Remove(filepath.Join(dbDir, e.Name()))
		}
	}
	return fm, nil
}

// Read reads the contents of the given block into the page.
func (fm *FileMgr) Read(blk BlockID, p *Page) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	f, err := fm.getFile(blk.FileName())
	if err != nil {
		return fmt.Errorf("cannot read block %v: %w", blk, err)
	}
	buf := p.contents()
	n, err := f.ReadAt(buf, int64(blk.Number()*fm.blockSize))
	if err != nil && err != io.EOF {
		return fmt.Errorf("cannot read block %v: %w", blk, err)
	}
	// Zero-fill any bytes past the end of file (block not yet fully written).
	for i := n; i < len(buf); i++ {
		buf[i] = 0
	}
	fm.stats.Read++
	return nil
}

// Write writes the contents of the page to the given block on disk.
func (fm *FileMgr) Write(blk BlockID, p *Page) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	f, err := fm.getFile(blk.FileName())
	if err != nil {
		return fmt.Errorf("cannot write block %v: %w", blk, err)
	}
	if _, err := f.WriteAt(p.contents(), int64(blk.Number()*fm.blockSize)); err != nil {
		return fmt.Errorf("cannot write block %v: %w", blk, err)
	}
	fm.stats.Written++
	return nil
}

// Length returns the number of blocks in the given file.
func (fm *FileMgr) Length(filename string) (int, error) {
	f, err := fm.getFile(filename)
	if err != nil {
		return 0, fmt.Errorf("cannot access %s: %w", filename, err)
	}
	info, err := f.Stat()
	if err != nil {
		return 0, fmt.Errorf("cannot access %s: %w", filename, err)
	}
	return int(info.Size() / int64(fm.blockSize)), nil
}

// Append appends a new zero-filled block to the end of the given file and
// returns its BlockID.
func (fm *FileMgr) Append(filename string) (BlockID, error) {
	newblknum, err := fm.Length(filename)
	if err != nil {
		return BlockID{}, err
	}
	fm.mu.Lock()
	defer fm.mu.Unlock()
	blk := NewBlockID(filename, newblknum)
	f, err := fm.getFile(filename)
	if err != nil {
		return BlockID{}, fmt.Errorf("cannot append block %v: %w", blk, err)
	}
	b := make([]byte, fm.blockSize)
	if _, err := f.WriteAt(b, int64(blk.Number()*fm.blockSize)); err != nil {
		return BlockID{}, fmt.Errorf("cannot append block %v: %w", blk, err)
	}
	fm.stats.Appended++
	return blk, nil
}

// Truncate removes the last block from the given file. Used during recovery to
// undo an append operation.
func (fm *FileMgr) Truncate(filename string) error {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	f, err := fm.getFile(filename)
	if err != nil {
		return fmt.Errorf("cannot truncate %s: %w", filename, err)
	}
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("cannot truncate %s: %w", filename, err)
	}
	newLength := info.Size() - int64(fm.blockSize)
	if newLength < 0 {
		return fmt.Errorf("cannot truncate %s: file is already empty", filename)
	}
	if err := f.Truncate(newLength); err != nil {
		return fmt.Errorf("cannot truncate %s: %w", filename, err)
	}
	return nil
}

// IsNew reports whether the database directory was newly created by this manager.
func (fm *FileMgr) IsNew() bool { return fm.isNew }

// BlockSize returns the fixed block size in bytes.
func (fm *FileMgr) BlockSize() int { return fm.blockSize }

// GetStats returns the accumulated I/O statistics.
func (fm *FileMgr) GetStats() Stats {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.stats
}

// Close closes all open file handles. It is not part of the original C# API but
// is useful for tests and clean shutdown in Go.
func (fm *FileMgr) Close() error {
	fm.openMu.Lock()
	defer fm.openMu.Unlock()
	var firstErr error
	for name, f := range fm.openFiles {
		if err := f.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
		delete(fm.openFiles, name)
	}
	return firstErr
}

func (fm *FileMgr) getFile(filename string) (*os.File, error) {
	fm.openMu.Lock()
	defer fm.openMu.Unlock()
	if f, ok := fm.openFiles[filename]; ok {
		return f, nil
	}
	path := filepath.Join(fm.dbDir, filename)
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	fm.openFiles[filename] = f
	return f, nil
}
