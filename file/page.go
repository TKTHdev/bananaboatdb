package file

import (
	"encoding/binary"
	"fmt"
)

// Page provides typed read/write access to an in-memory byte buffer that
// represents a single disk block.
//
// Primitives are stored little-endian (matching the C# BitConverter layout on
// x86). Strings are ASCII and null-terminated; byte arrays are length-prefixed
// with a 4-byte little-endian length.
type Page struct {
	bb []byte
}

// NewPage creates a page backed by a zero-filled buffer of the given block size.
func NewPage(blocksize int) *Page {
	return &Page{bb: make([]byte, blocksize)}
}

// NewPageFromBytes creates a page backed by an existing byte slice.
func NewPageFromBytes(b []byte) *Page {
	return &Page{bb: b}
}

// GetInt reads a 32-bit integer from the given byte offset.
func (p *Page) GetInt(offset int) int {
	return int(int32(binary.LittleEndian.Uint32(p.bb[offset:])))
}

// SetInt writes a 32-bit integer at the given byte offset. It returns an error
// if the write would exceed the page boundary.
func (p *Page) SetInt(offset, val int) error {
	if offset+4 > len(p.bb) {
		return fmt.Errorf("offset exceeds page size")
	}
	binary.LittleEndian.PutUint32(p.bb[offset:], uint32(int32(val)))
	return nil
}

// GetShort reads a 16-bit short from the given byte offset, returned as an int.
func (p *Page) GetShort(offset int) int {
	return int(int16(binary.LittleEndian.Uint16(p.bb[offset:])))
}

// SetShort writes a 16-bit short at the given byte offset. It returns an error
// if the write would exceed the page boundary.
func (p *Page) SetShort(offset int, val int16) error {
	if offset+2 > len(p.bb) {
		return fmt.Errorf("offset exceeds page size")
	}
	binary.LittleEndian.PutUint16(p.bb[offset:], uint16(val))
	return nil
}

// GetBool reads a boolean from the given byte offset.
func (p *Page) GetBool(offset int) bool {
	return p.bb[offset] != 0
}

// SetBool writes a boolean at the given byte offset. It returns an error if the
// write would exceed the page boundary.
func (p *Page) SetBool(offset int, val bool) error {
	if offset+1 > len(p.bb) {
		return fmt.Errorf("offset exceeds page size")
	}
	if val {
		p.bb[offset] = 1
	} else {
		p.bb[offset] = 0
	}
	return nil
}

// GetDate reads a date/time stored as a 64-bit value from the given byte offset.
func (p *Page) GetDate(offset int) int64 {
	return int64(binary.LittleEndian.Uint64(p.bb[offset:]))
}

// SetDate writes a date/time stored as a 64-bit value at the given byte offset.
// It returns an error if the write would exceed the page boundary.
func (p *Page) SetDate(offset int, val int64) error {
	if offset+8 > len(p.bb) {
		return fmt.Errorf("offset exceeds page size")
	}
	binary.LittleEndian.PutUint64(p.bb[offset:], uint64(val))
	return nil
}

// GetBytes reads a length-prefixed byte array from the given offset. The first 4
// bytes encode the length, followed by the data. The returned slice is a copy.
func (p *Page) GetBytes(offset int) []byte {
	length := int(binary.LittleEndian.Uint32(p.bb[offset:]))
	b := make([]byte, length)
	copy(b, p.bb[offset+4:offset+4+length])
	return b
}

// SetBytes writes a length-prefixed byte array at the given offset. It returns
// an error if the data would exceed the page boundary.
func (p *Page) SetBytes(offset int, b []byte) error {
	if offset+4+len(b) > len(p.bb) {
		return fmt.Errorf("data exceeds page size")
	}
	binary.LittleEndian.PutUint32(p.bb[offset:], uint32(len(b)))
	copy(p.bb[offset+4:], b)
	return nil
}

// GetString reads a null-terminated ASCII string from the given offset.
func (p *Page) GetString(offset int) string {
	end := offset
	for end < len(p.bb) && p.bb[end] != 0 {
		end++
	}
	return string(p.bb[offset:end])
}

// SetString writes a null-terminated ASCII string at the given offset. It
// returns an error if the string would exceed the page boundary.
func (p *Page) SetString(offset int, s string) error {
	b := []byte(s)
	if offset+len(b)+1 > len(p.bb) {
		return fmt.Errorf("data exceeds page size")
	}
	copy(p.bb[offset:], b)
	p.bb[offset+len(b)] = 0
	return nil
}

// MaxLength returns the maximum number of bytes needed to store a string of the
// given character length, including the null terminator. The charset is ASCII
// (one byte per character).
func MaxLength(strlen int) int {
	const bytesPerChar = 1
	return (strlen + 1) * bytesPerChar
}

// contents returns the underlying byte slice of this page. It is unexported;
// only the file package (e.g. FileMgr) reads and writes block bytes directly.
func (p *Page) contents() []byte {
	return p.bb
}
