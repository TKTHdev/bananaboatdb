package parse

import "errors"

// ErrBadSyntax is returned when the input does not match the expected grammar.
var ErrBadSyntax = errors.New("parse: bad syntax")

var keywords = map[string]bool{
	"select": true, "from": true, "where": true, "and": true,
	"insert": true, "into": true, "values": true, "delete": true,
	"update": true, "set": true, "create": true, "table": true,
	"varchar": true, "int": true, "view": true, "as": true,
	"index": true, "on": true,
}

// Lexer turns SQL text into a stream of tokens with match/consume helpers.
type Lexer struct {
	tok *streamTokenizer
}

// NewLexer creates a lexer over the input and primes the first token.
func NewLexer(s string) *Lexer {
	tok := newStreamTokenizer(s)
	tok.ordinaryChar('.')
	tok.wordChars('_', '_')
	tok.setLowerCaseMode(true)
	tok.nextToken()
	return &Lexer{tok: tok}
}

// MatchDelim reports whether the current token is the given delimiter.
func (l *Lexer) MatchDelim(d byte) bool { return int(d) == l.tok.ttype }

// MatchIntConstant reports whether the current token is an integer constant.
func (l *Lexer) MatchIntConstant() bool { return l.tok.ttype == ttNumber }

// MatchStringConstant reports whether the current token is a string constant.
func (l *Lexer) MatchStringConstant() bool { return l.tok.ttype == '\'' }

// MatchKeyword reports whether the current token is the given keyword.
func (l *Lexer) MatchKeyword(w string) bool {
	return l.tok.ttype == ttWord && l.tok.sval == w
}

// MatchID reports whether the current token is an identifier (non-keyword word).
func (l *Lexer) MatchID() bool {
	return l.tok.ttype == ttWord && !keywords[l.tok.sval]
}

// EatDelim consumes the current token if it matches the delimiter.
func (l *Lexer) EatDelim(d byte) error {
	if !l.MatchDelim(d) {
		return ErrBadSyntax
	}
	l.tok.nextToken()
	return nil
}

// EatIntConstant consumes and returns the current integer constant.
func (l *Lexer) EatIntConstant() (int, error) {
	if !l.MatchIntConstant() {
		return 0, ErrBadSyntax
	}
	i := int(l.tok.nval)
	l.tok.nextToken()
	return i, nil
}

// EatStringConstant consumes and returns the current string constant.
func (l *Lexer) EatStringConstant() (string, error) {
	if !l.MatchStringConstant() {
		return "", ErrBadSyntax
	}
	s := l.tok.sval
	l.tok.nextToken()
	return s, nil
}

// MatchOp reports whether the current token starts a comparison operator
// (one of = < > !).
func (l *Lexer) MatchOp() bool {
	switch l.tok.ttype {
	case '=', '<', '>', '!':
		return true
	default:
		return false
	}
}

// EatOp consumes a comparison operator and returns its textual form. It accepts
// the one-character operators =, <, > and the two-character operators <=, >=,
// <>, !=. A lone ! is a syntax error.
//
// Because the underlying tokenizer does not preserve inter-token whitespace, a
// spaced form such as "< =" is also accepted as "<="; this minor imprecision is
// acceptable for this educational engine.
func (l *Lexer) EatOp() (string, error) {
	first := l.tok.ttype
	switch first {
	case '=', '<', '>', '!':
	default:
		return "", ErrBadSyntax
	}
	l.tok.nextToken()
	switch {
	case l.tok.ttype == '=' && (first == '<' || first == '>' || first == '!'):
		l.tok.nextToken()
		return string(rune(first)) + "=", nil
	case first == '<' && l.tok.ttype == '>':
		l.tok.nextToken()
		return "<>", nil
	case first == '!':
		return "", ErrBadSyntax
	default:
		return string(rune(first)), nil
	}
}

// EatKeyword consumes the current token if it matches the keyword.
func (l *Lexer) EatKeyword(w string) error {
	if !l.MatchKeyword(w) {
		return ErrBadSyntax
	}
	l.tok.nextToken()
	return nil
}

// EatID consumes and returns the current identifier.
func (l *Lexer) EatID() (string, error) {
	if !l.MatchID() {
		return "", ErrBadSyntax
	}
	s := l.tok.sval
	l.tok.nextToken()
	return s, nil
}
