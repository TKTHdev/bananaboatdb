// Package log implements the write-ahead log (WAL). Log records are appended to
// an in-memory page and flushed to disk when the page is full or when an explicit
// flush is requested. Records are written from the end of the page toward the
// front; the first integer in the page stores the boundary (the offset of the
// most recently written record).
package log

import "github.com/TKTHdev/bananaboatdb/file"

// LogMgr manages the write-ahead log for a single log file.
type LogMgr struct {
	fm           *file.FileMgr
	logfile      string
	logpage      *file.Page
	currentblk   file.BlockID
	latestLSN    int
	lastSavedLSN int
}

// NewLogMgr creates a log manager. If the log file is empty, an initial block is
// appended; otherwise the last existing block is loaded into memory.
func NewLogMgr(fm *file.FileMgr, logfile string) (*LogMgr, error) {
	lm := &LogMgr{
		fm:      fm,
		logfile: logfile,
		logpage: file.NewPage(fm.BlockSize()),
	}
	logsize, err := fm.Length(logfile)
	if err != nil {
		return nil, err
	}
	if logsize == 0 {
		blk, err := lm.appendNewBlock()
		if err != nil {
			return nil, err
		}
		lm.currentblk = blk
	} else {
		lm.currentblk = file.NewBlockID(logfile, logsize-1)
		if err := fm.Read(lm.currentblk, lm.logpage); err != nil {
			return nil, err
		}
	}
	return lm, nil
}

// Flush ensures that the log record with the given LSN (and all earlier records
// on the same page) has been written to disk.
func (lm *LogMgr) Flush(lsn int) error {
	if lsn >= lm.lastSavedLSN {
		return lm.flush()
	}
	return nil
}

// Backward flushes the current log page and returns an iterator over all log
// records in reverse order (most recent first).
func (lm *LogMgr) Backward() (*BackwardLogIterator, error) {
	if err := lm.flush(); err != nil {
		return nil, err
	}
	return newBackwardLogIterator(lm.fm, lm.currentblk)
}

// Forward flushes the current log page and returns an iterator over all log
// records in chronological order (oldest first).
func (lm *LogMgr) Forward() (*ForwardLogIterator, error) {
	if err := lm.flush(); err != nil {
		return nil, err
	}
	return newForwardLogIterator(lm.fm, lm.currentblk)
}

// Append appends a raw log record to the in-memory log page, flushing and
// allocating a new block if the page is full. It returns the LSN assigned to the
// new record. The record is not guaranteed to be on disk until Flush is called.
func (lm *LogMgr) Append(logrec []byte) (int, error) {
	boundary := lm.logpage.GetInt(0)
	recsize := len(logrec)
	bytesneeded := recsize + 4
	if boundary-bytesneeded < 4 {
		if err := lm.flush(); err != nil {
			return 0, err
		}
		blk, err := lm.appendNewBlock()
		if err != nil {
			return 0, err
		}
		lm.currentblk = blk
		boundary = lm.logpage.GetInt(0)
	}
	recpos := boundary - bytesneeded
	if err := lm.logpage.SetBytes(recpos, logrec); err != nil {
		return 0, err
	}
	if err := lm.logpage.SetInt(0, recpos); err != nil {
		return 0, err
	}
	lm.latestLSN++
	return lm.latestLSN, nil
}

func (lm *LogMgr) appendNewBlock() (file.BlockID, error) {
	blk, err := lm.fm.Append(lm.logfile)
	if err != nil {
		return file.BlockID{}, err
	}
	if err := lm.logpage.SetInt(0, lm.fm.BlockSize()); err != nil {
		return file.BlockID{}, err
	}
	if err := lm.fm.Write(blk, lm.logpage); err != nil {
		return file.BlockID{}, err
	}
	return blk, nil
}

func (lm *LogMgr) flush() error {
	if err := lm.fm.Write(lm.currentblk, lm.logpage); err != nil {
		return err
	}
	lm.lastSavedLSN = lm.latestLSN
	return nil
}
