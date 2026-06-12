package record

import (
	"github.com/TKTHdev/bananaboatdb/file"
	"github.com/TKTHdev/bananaboatdb/tx"
)

// Slot flag values.
const (
	slotEmpty = 0
	slotUsed  = 1
)

// RecordPage wraps a single block as a sequence of fixed-size record slots. Each
// slot starts with an empty/in-use flag followed by the field data described by a
// Layout. All access goes through the owning transaction.
type RecordPage struct {
	tx     *tx.Transaction
	blk    file.BlockID
	layout *Layout
}

// NewRecordPage binds a record page to the block and pins it via the transaction.
func NewRecordPage(t *tx.Transaction, blk file.BlockID, layout *Layout) (*RecordPage, error) {
	if err := t.Pin(blk); err != nil {
		return nil, err
	}
	return &RecordPage{tx: t, blk: blk, layout: layout}, nil
}

// GetInt returns the integer value of the named field at the slot.
func (rp *RecordPage) GetInt(slot int, fieldname string) (int, error) {
	fldpos := rp.offset(slot) + rp.layout.GetOffset(fieldname)
	return rp.tx.GetInt(rp.blk, fldpos)
}

// GetString returns the string value of the named field at the slot.
func (rp *RecordPage) GetString(slot int, fieldname string) (string, error) {
	fldpos := rp.offset(slot) + rp.layout.GetOffset(fieldname)
	return rp.tx.GetString(rp.blk, fldpos)
}

// SetInt stores an integer value at the named field in the slot.
func (rp *RecordPage) SetInt(slot int, fieldname string, value int) error {
	fldpos := rp.offset(slot) + rp.layout.GetOffset(fieldname)
	return rp.tx.SetInt(rp.blk, fldpos, value, true)
}

// SetString stores a string value at the named field in the slot.
func (rp *RecordPage) SetString(slot int, fieldname string, value string) error {
	fldpos := rp.offset(slot) + rp.layout.GetOffset(fieldname)
	return rp.tx.SetString(rp.blk, fldpos, value, true)
}

// Delete marks the slot as empty so it can be reused.
func (rp *RecordPage) Delete(slot int) error {
	return rp.setFlag(slot, slotEmpty)
}

// Format initializes every slot as empty, zeroing all fields. The writes are not
// logged because formatting precedes any meaningful data.
func (rp *RecordPage) Format() error {
	slot := 0
	for rp.isValidSlot(slot) {
		if err := rp.tx.SetInt(rp.blk, rp.offset(slot), slotEmpty, false); err != nil {
			return err
		}
		sch := rp.layout.GetSchema()
		for _, fieldname := range sch.Fields() {
			fldpos := rp.offset(slot) + rp.layout.GetOffset(fieldname)
			if sch.Type(fieldname) == Integer {
				if err := rp.tx.SetInt(rp.blk, fldpos, 0, false); err != nil {
					return err
				}
			} else {
				if err := rp.tx.SetString(rp.blk, fldpos, "", false); err != nil {
					return err
				}
			}
		}
		slot++
	}
	return nil
}

// NextAfter returns the first used slot strictly after slot, or -1 if none.
func (rp *RecordPage) NextAfter(slot int) (int, error) {
	return rp.searchAfter(slot, slotUsed)
}

// InsertAfter finds the first empty slot after slot, marks it used, and returns
// its index, or -1 if no empty slot exists.
func (rp *RecordPage) InsertAfter(slot int) (int, error) {
	newslot, err := rp.searchAfter(slot, slotEmpty)
	if err != nil {
		return -1, err
	}
	if newslot >= 0 {
		if err := rp.setFlag(newslot, slotUsed); err != nil {
			return -1, err
		}
	}
	return newslot, nil
}

// Block returns the block this page wraps.
func (rp *RecordPage) Block() file.BlockID { return rp.blk }

func (rp *RecordPage) setFlag(slot, flag int) error {
	return rp.tx.SetInt(rp.blk, rp.offset(slot), flag, true)
}

func (rp *RecordPage) searchAfter(slot, flag int) (int, error) {
	slot++
	for rp.isValidSlot(slot) {
		v, err := rp.tx.GetInt(rp.blk, rp.offset(slot))
		if err != nil {
			return -1, err
		}
		if v == flag {
			return slot, nil
		}
		slot++
	}
	return -1, nil
}

func (rp *RecordPage) isValidSlot(slot int) bool {
	return rp.offset(slot+1) <= rp.tx.BlockSize()
}

func (rp *RecordPage) offset(slot int) int {
	return slot * rp.layout.GetSlotSize()
}
