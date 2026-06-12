package file

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBlockIDExposesConstructorValues(t *testing.T) {
	blk := NewBlockID("test.tbl", 42)
	if blk.FileName() != "test.tbl" {
		t.Errorf("FileName() = %q, want %q", blk.FileName(), "test.tbl")
	}
	if blk.Number() != 42 {
		t.Errorf("Number() = %d, want 42", blk.Number())
	}
}

func TestBlockIDEquality(t *testing.T) {
	left := NewBlockID("data.tbl", 3)
	same := NewBlockID("data.tbl", 3)
	differentFile := NewBlockID("other.tbl", 3)
	differentBlock := NewBlockID("data.tbl", 4)

	if !left.Equals(same) {
		t.Error("expected equal block ids to compare equal")
	}
	if !same.Equals(left) {
		t.Error("expected equality to be symmetric")
	}
	if left.Equals(differentFile) {
		t.Error("different file names should not be equal")
	}
	if left.Equals(differentBlock) {
		t.Error("different block numbers should not be equal")
	}
	// Usable as a comparable map key.
	m := map[BlockID]int{left: 1}
	if m[same] != 1 {
		t.Error("equal block ids should map to the same key")
	}
}

func TestBlockIDToStringFormat(t *testing.T) {
	blk := NewBlockID("students.tbl", 7)
	if got := blk.String(); got != "[filestudents.tbl, block 7] " {
		t.Errorf("String() = %q", got)
	}
}

func TestPageIntRoundTrip(t *testing.T) {
	p := NewPage(64)
	if err := p.SetInt(0, 123456789); err != nil {
		t.Fatal(err)
	}
	if err := p.SetInt(8, -17); err != nil {
		t.Fatal(err)
	}
	if got := p.GetInt(0); got != 123456789 {
		t.Errorf("GetInt(0) = %d", got)
	}
	if got := p.GetInt(8); got != -17 {
		t.Errorf("GetInt(8) = %d", got)
	}
}

func TestPageByteRoundTripAndIsolation(t *testing.T) {
	p := NewPage(64)
	b := []byte{1, 2, 3, 4, 5}
	if err := p.SetBytes(4, b); err != nil {
		t.Fatal(err)
	}
	b[0] = 99 // mutating the source must not affect stored bytes

	stored := p.GetBytes(4)
	stored[1] = 88 // mutating the read copy must not affect the page

	if !bytes.Equal(p.GetBytes(4), []byte{1, 2, 3, 4, 5}) {
		t.Errorf("stored bytes were aliased: %v", p.GetBytes(4))
	}
}

func TestPageStringRoundTrip(t *testing.T) {
	p := NewPage(64)
	if err := p.SetString(12, "bananaboatdb"); err != nil {
		t.Fatal(err)
	}
	if err := p.SetString(12, "db"); err != nil {
		t.Fatal(err)
	}
	if got := p.GetString(12); got != "db" {
		t.Errorf("GetString(12) = %q", got)
	}
}

func TestPageSetIntBoundary(t *testing.T) {
	p := NewPage(4)
	if err := p.SetInt(2, 1); err == nil {
		t.Error("expected boundary error writing past page end")
	}
}

func TestMaxLength(t *testing.T) {
	if got := MaxLength(10); got != 11 {
		t.Errorf("MaxLength(10) = %d, want 11", got)
	}
}

func TestFileMgrCreatesMissingDirectory(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "missing")
	fm, err := NewFileMgr(dbPath, 128)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	if info, err := os.Stat(dbPath); err != nil || !info.IsDir() {
		t.Error("constructor should create a missing database directory")
	}
	if !fm.IsNew() {
		t.Error("missing directories should be reported as new")
	}
	if fm.BlockSize() != 128 {
		t.Errorf("BlockSize() = %d", fm.BlockSize())
	}
}

func TestFileMgrExistingDirectoryIsNotNew(t *testing.T) {
	dbPath := t.TempDir() // already exists
	fm, err := NewFileMgr(dbPath, 256)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	if fm.IsNew() {
		t.Error("existing directories should not be reported as new")
	}
	if fm.BlockSize() != 256 {
		t.Errorf("BlockSize() = %d", fm.BlockSize())
	}
}

func TestFileMgrRemovesTempFiles(t *testing.T) {
	dbPath := t.TempDir()
	if err := os.WriteFile(filepath.Join(dbPath, "temp123.tbl"), []byte("delete me"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dbPath, "users.tbl"), []byte("keep me"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, err := NewFileMgr(dbPath, 128)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	if _, err := os.Stat(filepath.Join(dbPath, "temp123.tbl")); !os.IsNotExist(err) {
		t.Error("temp-prefixed files should be removed")
	}
	if _, err := os.Stat(filepath.Join(dbPath, "users.tbl")); err != nil {
		t.Error("non-temp files should remain")
	}
}

func TestFileMgrReadWriteRoundTrip(t *testing.T) {
	fm, err := NewFileMgr(t.TempDir(), 128)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	blk := NewBlockID("data.tbl", 0)
	wp := NewPage(128)
	_ = wp.SetInt(0, 99)
	_ = wp.SetString(8, "alpha")
	if err := fm.Write(blk, wp); err != nil {
		t.Fatal(err)
	}
	rp := NewPage(128)
	if err := fm.Read(blk, rp); err != nil {
		t.Fatal(err)
	}
	if rp.GetInt(0) != 99 {
		t.Errorf("GetInt(0) = %d", rp.GetInt(0))
	}
	if rp.GetString(8) != "alpha" {
		t.Errorf("GetString(8) = %q", rp.GetString(8))
	}
}

func TestFileMgrLengthTracksWrittenBlocks(t *testing.T) {
	fm, err := NewFileMgr(t.TempDir(), 64)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	p := NewPage(64)
	_ = p.SetInt(0, 7)
	if n, _ := fm.Length("data.tbl"); n != 0 {
		t.Errorf("initial Length = %d, want 0", n)
	}
	if err := fm.Write(NewBlockID("data.tbl", 2), p); err != nil {
		t.Fatal(err)
	}
	if n, _ := fm.Length("data.tbl"); n != 3 {
		t.Errorf("Length after writing block 2 = %d, want 3", n)
	}
}

func TestFileMgrLengthIsPerFile(t *testing.T) {
	fm, err := NewFileMgr(t.TempDir(), 64)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	p := NewPage(64)
	_ = p.SetInt(0, 1)
	if err := fm.Write(NewBlockID("users.tbl", 0), p); err != nil {
		t.Fatal(err)
	}
	if err := fm.Write(NewBlockID("orders.tbl", 1), p); err != nil {
		t.Fatal(err)
	}
	if n, _ := fm.Length("users.tbl"); n != 1 {
		t.Errorf("users.tbl Length = %d, want 1", n)
	}
	if n, _ := fm.Length("orders.tbl"); n != 2 {
		t.Errorf("orders.tbl Length = %d, want 2", n)
	}
}

func TestFileMgrAppendAndTruncate(t *testing.T) {
	fm, err := NewFileMgr(t.TempDir(), 64)
	if err != nil {
		t.Fatal(err)
	}
	defer fm.Close()
	blk, err := fm.Append("t.tbl")
	if err != nil {
		t.Fatal(err)
	}
	if blk.Number() != 0 {
		t.Errorf("first appended block number = %d, want 0", blk.Number())
	}
	if _, err := fm.Append("t.tbl"); err != nil {
		t.Fatal(err)
	}
	if n, _ := fm.Length("t.tbl"); n != 2 {
		t.Errorf("Length = %d, want 2", n)
	}
	if err := fm.Truncate("t.tbl"); err != nil {
		t.Fatal(err)
	}
	if n, _ := fm.Length("t.tbl"); n != 1 {
		t.Errorf("Length after truncate = %d, want 1", n)
	}
}
