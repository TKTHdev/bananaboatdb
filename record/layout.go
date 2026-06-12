package record

import "github.com/TKTHdev/bananaboatdb/file"

// Layout describes how a record is laid out within a block: the byte offset of
// each field within a slot and the total slot size. The first 4 bytes of every
// slot hold the empty/in-use flag.
type Layout struct {
	schema   *Schema
	offsets  map[string]int
	slotsize int
}

// NewLayout builds a layout from a schema, computing field offsets and slot size.
func NewLayout(schema *Schema) *Layout {
	offsets := make(map[string]int)
	pos := 4 // space for the empty/in-use flag
	for _, fieldname := range schema.Fields() {
		offsets[fieldname] = pos
		pos += lengthInBytes(schema, fieldname)
	}
	return &Layout{schema: schema, offsets: offsets, slotsize: pos}
}

// NewLayoutFromMetadata reconstructs a layout from a persisted schema, offsets,
// and slot size (used when loading a table's layout from the catalog).
func NewLayoutFromMetadata(schema *Schema, offsets map[string]int, slotsize int) *Layout {
	return &Layout{schema: schema, offsets: offsets, slotsize: slotsize}
}

// GetSchema returns the schema this layout describes.
func (l *Layout) GetSchema() *Schema { return l.schema }

// GetOffset returns the byte offset of the field within a slot.
func (l *Layout) GetOffset(fieldname string) int { return l.offsets[fieldname] }

// GetSlotSize returns the total size of a single slot in bytes.
func (l *Layout) GetSlotSize() int { return l.slotsize }

func lengthInBytes(schema *Schema, fieldname string) int {
	if schema.Type(fieldname) == Integer {
		return 4
	}
	return file.MaxLength(schema.Length(fieldname))
}
