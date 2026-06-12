// Package record implements the record manager: schemas, physical slot layouts,
// record identifiers, and record pages that store fixed-size record slots within
// a block. All page access goes through a transaction so it is logged and locked.
package record

// SQL field type tags.
const (
	Integer = 0 // integer column
	Varchar = 1 // variable-length string column
)

type fieldInfo struct {
	typ    int
	length int
}

// Schema describes the logical layout of a record: an ordered list of fields,
// each with a SQL type and length.
type Schema struct {
	fields []string
	info   map[string]fieldInfo
}

// NewSchema creates an empty schema.
func NewSchema() *Schema {
	return &Schema{info: make(map[string]fieldInfo)}
}

// AddField adds a field of the given type and length. For string fields length
// is the maximum number of characters; it is ignored for integers.
func (s *Schema) AddField(fieldname string, typ, length int) {
	s.fields = append(s.fields, fieldname)
	s.info[fieldname] = fieldInfo{typ: typ, length: length}
}

// AddIntField adds an integer field.
func (s *Schema) AddIntField(fieldname string) { s.AddField(fieldname, Integer, 0) }

// AddStringField adds a variable-length string field with the given max length.
func (s *Schema) AddStringField(fieldname string, length int) {
	s.AddField(fieldname, Varchar, length)
}

// Add copies a single field from another schema into this one.
func (s *Schema) Add(fieldname string, sch *Schema) {
	s.AddField(fieldname, sch.Type(fieldname), sch.Length(fieldname))
}

// AddAll copies every field of the given schema into this one, preserving order.
func (s *Schema) AddAll(sch *Schema) {
	for _, fieldname := range sch.fields {
		s.Add(fieldname, sch)
	}
}

// Fields returns the field names in declaration order.
func (s *Schema) Fields() []string { return s.fields }

// HasField reports whether the schema contains the named field.
func (s *Schema) HasField(fieldname string) bool {
	_, ok := s.info[fieldname]
	return ok
}

// Type returns the SQL type code of the named field.
func (s *Schema) Type(fieldname string) int { return s.info[fieldname].typ }

// Length returns the declared length of the named field (string fields only).
func (s *Schema) Length(fieldname string) int { return s.info[fieldname].length }
