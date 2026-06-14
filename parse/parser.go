package parse

import (
	"github.com/TKTHdev/bananaboatdb/query"
	"github.com/TKTHdev/bananaboatdb/record"
)

// Parser is a recursive-descent SQL parser for SELECT, INSERT, DELETE, UPDATE,
// and the CREATE TABLE / VIEW / INDEX forms.
type Parser struct {
	lex *Lexer
}

// NewParser creates a parser over the given SQL source.
func NewParser(s string) *Parser { return &Parser{lex: NewLexer(s)} }

// Field parses a single field name.
func (p *Parser) Field() (string, error) { return p.lex.EatID() }

// Constant parses a literal constant (string or integer).
func (p *Parser) Constant() (query.Constant, error) {
	if p.lex.MatchStringConstant() {
		s, err := p.lex.EatStringConstant()
		if err != nil {
			return query.Constant{}, err
		}
		return query.NewStringConstant(s), nil
	}
	i, err := p.lex.EatIntConstant()
	if err != nil {
		return query.Constant{}, err
	}
	return query.NewIntConstant(i), nil
}

// Expression parses a field reference or a literal constant.
func (p *Parser) Expression() (*query.Expression, error) {
	if p.lex.MatchID() {
		f, err := p.Field()
		if err != nil {
			return nil, err
		}
		return query.NewFieldExpression(f), nil
	}
	c, err := p.Constant()
	if err != nil {
		return nil, err
	}
	return query.NewConstExpression(c), nil
}

// Term parses a single comparison term of the form expr <op> expr, where <op>
// is one of = <> != < <= > >=.
func (p *Parser) Term() (*query.Term, error) {
	lhs, err := p.Expression()
	if err != nil {
		return nil, err
	}
	opStr, err := p.lex.EatOp()
	if err != nil {
		return nil, err
	}
	op, ok := query.ParseCompOp(opStr)
	if !ok {
		return nil, ErrBadSyntax
	}
	rhs, err := p.Expression()
	if err != nil {
		return nil, err
	}
	return query.NewTermOp(lhs, op, rhs), nil
}

// Predicate parses a conjunction of AND-separated terms.
func (p *Parser) Predicate() (*query.Predicate, error) {
	t, err := p.Term()
	if err != nil {
		return nil, err
	}
	pred := query.NewPredicateFromTerm(t)
	if p.lex.MatchKeyword("and") {
		if err := p.lex.EatKeyword("and"); err != nil {
			return nil, err
		}
		rest, err := p.Predicate()
		if err != nil {
			return nil, err
		}
		pred.ConjoinWith(rest)
	}
	return pred, nil
}

// Query parses a SELECT statement.
func (p *Parser) Query() (*QueryData, error) {
	if err := p.lex.EatKeyword("select"); err != nil {
		return nil, err
	}
	fields, err := p.selectList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("from"); err != nil {
		return nil, err
	}
	tables, err := p.tableList()
	if err != nil {
		return nil, err
	}
	pred := query.NewPredicate()
	if p.lex.MatchKeyword("where") {
		if err := p.lex.EatKeyword("where"); err != nil {
			return nil, err
		}
		if pred, err = p.Predicate(); err != nil {
			return nil, err
		}
	}
	return NewQueryData(fields, tables, pred), nil
}

func (p *Parser) selectList() ([]string, error) {
	f, err := p.Field()
	if err != nil {
		return nil, err
	}
	list := []string{f}
	if p.lex.MatchDelim(',') {
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
		rest, err := p.selectList()
		if err != nil {
			return nil, err
		}
		list = append(list, rest...)
	}
	return list, nil
}

func (p *Parser) tableList() ([]string, error) {
	id, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	list := []string{id}
	if p.lex.MatchDelim(',') {
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
		rest, err := p.tableList()
		if err != nil {
			return nil, err
		}
		list = append(list, rest...)
	}
	return list, nil
}

// UpdateCmd parses an INSERT, DELETE, UPDATE, or CREATE statement. The concrete
// type of the returned value is one of *InsertData, *DeleteData, *ModifyData,
// *CreateTableData, *CreateViewData, or *CreateIndexData.
func (p *Parser) UpdateCmd() (interface{}, error) {
	switch {
	case p.lex.MatchKeyword("insert"):
		return p.Insert()
	case p.lex.MatchKeyword("delete"):
		return p.Delete()
	case p.lex.MatchKeyword("update"):
		return p.Modify()
	default:
		return p.create()
	}
}

func (p *Parser) create() (interface{}, error) {
	if err := p.lex.EatKeyword("create"); err != nil {
		return nil, err
	}
	switch {
	case p.lex.MatchKeyword("table"):
		return p.createTable()
	case p.lex.MatchKeyword("view"):
		return p.createView()
	default:
		return p.createIndex()
	}
}

// Delete parses a DELETE statement.
func (p *Parser) Delete() (*DeleteData, error) {
	if err := p.lex.EatKeyword("delete"); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("from"); err != nil {
		return nil, err
	}
	tblname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	pred := query.NewPredicate()
	if p.lex.MatchKeyword("where") {
		if err := p.lex.EatKeyword("where"); err != nil {
			return nil, err
		}
		if pred, err = p.Predicate(); err != nil {
			return nil, err
		}
	}
	return NewDeleteData(tblname, pred), nil
}

// Insert parses an INSERT statement.
func (p *Parser) Insert() (*InsertData, error) {
	if err := p.lex.EatKeyword("insert"); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("into"); err != nil {
		return nil, err
	}
	tblname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	flds, err := p.fieldList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("values"); err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	vals, err := p.constList()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewInsertData(tblname, flds, vals), nil
}

func (p *Parser) fieldList() ([]string, error) {
	f, err := p.Field()
	if err != nil {
		return nil, err
	}
	list := []string{f}
	if p.lex.MatchDelim(',') {
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
		rest, err := p.fieldList()
		if err != nil {
			return nil, err
		}
		list = append(list, rest...)
	}
	return list, nil
}

func (p *Parser) constList() ([]query.Constant, error) {
	c, err := p.Constant()
	if err != nil {
		return nil, err
	}
	list := []query.Constant{c}
	if p.lex.MatchDelim(',') {
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
		rest, err := p.constList()
		if err != nil {
			return nil, err
		}
		list = append(list, rest...)
	}
	return list, nil
}

// Modify parses an UPDATE statement.
func (p *Parser) Modify() (*ModifyData, error) {
	if err := p.lex.EatKeyword("update"); err != nil {
		return nil, err
	}
	tblname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("set"); err != nil {
		return nil, err
	}
	fldname, err := p.Field()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('='); err != nil {
		return nil, err
	}
	newval, err := p.Expression()
	if err != nil {
		return nil, err
	}
	pred := query.NewPredicate()
	if p.lex.MatchKeyword("where") {
		if err := p.lex.EatKeyword("where"); err != nil {
			return nil, err
		}
		if pred, err = p.Predicate(); err != nil {
			return nil, err
		}
	}
	return NewModifyData(tblname, fldname, newval, pred), nil
}

func (p *Parser) createTable() (*CreateTableData, error) {
	if err := p.lex.EatKeyword("table"); err != nil {
		return nil, err
	}
	tblname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	sch, err := p.fieldDefs()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewCreateTableData(tblname, sch), nil
}

func (p *Parser) fieldDefs() (*record.Schema, error) {
	schema, err := p.fieldDef()
	if err != nil {
		return nil, err
	}
	if p.lex.MatchDelim(',') {
		if err := p.lex.EatDelim(','); err != nil {
			return nil, err
		}
		rest, err := p.fieldDefs()
		if err != nil {
			return nil, err
		}
		schema.AddAll(rest)
	}
	return schema, nil
}

func (p *Parser) fieldDef() (*record.Schema, error) {
	fldname, err := p.Field()
	if err != nil {
		return nil, err
	}
	return p.fieldType(fldname)
}

func (p *Parser) fieldType(fldname string) (*record.Schema, error) {
	schema := record.NewSchema()
	if p.lex.MatchKeyword("int") {
		if err := p.lex.EatKeyword("int"); err != nil {
			return nil, err
		}
		schema.AddIntField(fldname)
	} else {
		if err := p.lex.EatKeyword("varchar"); err != nil {
			return nil, err
		}
		if err := p.lex.EatDelim('('); err != nil {
			return nil, err
		}
		strLen, err := p.lex.EatIntConstant()
		if err != nil {
			return nil, err
		}
		if err := p.lex.EatDelim(')'); err != nil {
			return nil, err
		}
		schema.AddStringField(fldname, strLen)
	}
	return schema, nil
}

func (p *Parser) createView() (*CreateViewData, error) {
	if err := p.lex.EatKeyword("view"); err != nil {
		return nil, err
	}
	viewname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("as"); err != nil {
		return nil, err
	}
	qd, err := p.Query()
	if err != nil {
		return nil, err
	}
	return NewCreateViewData(viewname, qd), nil
}

func (p *Parser) createIndex() (*CreateIndexData, error) {
	if err := p.lex.EatKeyword("index"); err != nil {
		return nil, err
	}
	idxname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatKeyword("on"); err != nil {
		return nil, err
	}
	tblname, err := p.lex.EatID()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim('('); err != nil {
		return nil, err
	}
	fldname, err := p.Field()
	if err != nil {
		return nil, err
	}
	if err := p.lex.EatDelim(')'); err != nil {
		return nil, err
	}
	return NewCreateIndexData(idxname, tblname, fldname), nil
}
