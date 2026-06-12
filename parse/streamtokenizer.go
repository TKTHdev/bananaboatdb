// Package parse implements the SQL lexer and recursive-descent parser. The parser
// produces small data records (QueryData, InsertData, ...) that the planner turns
// into executable plans.
package parse

import "strings"

// Token-type values for the tokenizer.
const (
	ttEOF    = -1
	ttEOL    = '\n'
	ttNumber = -2
	ttWord   = -3
)

const (
	ctWhitespace = 1
	ctAlpha      = 2
	ctNumeric    = 4
	ctQuote      = 8
)

// streamTokenizer is a port of java.io.StreamTokenizer (the subset the lexer
// needs), reading from an in-memory string and exposing one look-ahead token.
type streamTokenizer struct {
	input []byte
	pos   int
	peekc int // -2 means "no pushed-back char"

	ttype int
	sval  string
	nval  float64

	ct            [256]byte
	lowerCaseMode bool
}

func newStreamTokenizer(s string) *streamTokenizer {
	st := &streamTokenizer{input: []byte(s), peekc: -2, ttype: ttEOF}
	st.whitespaceChars(0, ' ')
	st.wordChars('a', 'z')
	st.wordChars('A', 'Z')
	st.wordChars(160, 255)
	st.ordinaryChars('!', '/')
	st.ordinaryChars(':', '@')
	st.ordinaryChars('[', '`')
	st.ordinaryChars('{', 127)
	st.quoteChar('"')
	st.quoteChar('\'')
	st.parseNumbers()
	return st
}

func (st *streamTokenizer) ordinaryChar(ch int) {
	if ch >= 0 && ch < len(st.ct) {
		st.ct[ch] = 0
	}
}

func (st *streamTokenizer) ordinaryChars(low, hi int) {
	for i := max(low, 0); i <= min(hi, len(st.ct)-1); i++ {
		st.ct[i] = 0
	}
}

func (st *streamTokenizer) wordChars(low, hi int) {
	for i := max(low, 0); i <= min(hi, len(st.ct)-1); i++ {
		st.ct[i] |= ctAlpha
	}
}

func (st *streamTokenizer) whitespaceChars(low, hi int) {
	for i := max(low, 0); i <= min(hi, len(st.ct)-1); i++ {
		st.ct[i] = ctWhitespace
	}
}

func (st *streamTokenizer) quoteChar(ch int) {
	if ch >= 0 && ch < len(st.ct) {
		st.ct[ch] = ctQuote
	}
}

func (st *streamTokenizer) parseNumbers() {
	for i := '0'; i <= '9'; i++ {
		st.ct[i] |= ctNumeric
	}
	st.ct['.'] |= ctNumeric
	st.ct['-'] |= ctNumeric
}

func (st *streamTokenizer) setLowerCaseMode(fl bool) { st.lowerCaseMode = fl }

func (st *streamTokenizer) readRaw() int {
	if st.pos < len(st.input) {
		c := int(st.input[st.pos])
		st.pos++
		return c
	}
	return -1
}

func (st *streamTokenizer) read() int {
	if st.peekc != -2 {
		c := st.peekc
		st.peekc = -2
		return c
	}
	return st.readRaw()
}

func (st *streamTokenizer) peekNext() int {
	if st.peekc == -2 {
		st.peekc = st.readRaw()
	}
	return st.peekc
}

// nextToken advances to the next token, updating ttype/sval/nval.
func (st *streamTokenizer) nextToken() int {
	st.sval = ""
	c := st.read()

	for c != -1 {
		var ct byte = ctAlpha
		if c < len(st.ct) {
			ct = st.ct[c]
		}
		if ct&ctWhitespace == 0 {
			break
		}
		c = st.read()
	}

	if c == -1 {
		st.ttype = ttEOF
		return st.ttype
	}

	ctype := byte(ctAlpha)
	if c < len(st.ct) {
		ctype = st.ct[c]
	}

	if ctype&ctAlpha != 0 {
		var sb strings.Builder
		for {
			sb.WriteByte(byte(c))
			c = st.read()
			if c < 0 || c >= len(st.ct) {
				ctype = 0
			} else {
				ctype = st.ct[c]
			}
			if c == -1 || ctype&(ctAlpha|ctNumeric) == 0 {
				break
			}
		}
		if c != -1 {
			st.peekc = c
		}
		s := sb.String()
		if st.lowerCaseMode {
			s = strings.ToLower(s)
		}
		st.sval = s
		st.ttype = ttWord
		return st.ttype
	}

	if ctype&ctNumeric != 0 {
		negative := false
		if c == '-' {
			next := st.peekNext()
			nextIsNumeric := next >= 0 && next < len(st.ct) && st.ct[next]&ctNumeric != 0 && next != '-'
			if !nextIsNumeric {
				st.ttype = c
				return st.ttype
			}
			negative = true
			c = st.read()
		}

		v := 0.0
		decimalSeen := c == '.'
		decimalScale := 0.1
		for c != -1 {
			switch {
			case c >= '0' && c <= '9':
				if decimalSeen {
					v += float64(c-'0') * decimalScale
					decimalScale /= 10
				} else {
					v = v*10 + float64(c-'0')
				}
				c = st.read()
			case c == '.' && !decimalSeen:
				decimalSeen = true
				c = st.read()
			default:
				goto numdone
			}
		}
	numdone:
		if c != -1 {
			st.peekc = c
		}
		if negative {
			v = -v
		}
		st.nval = v
		st.ttype = ttNumber
		return st.ttype
	}

	if ctype&ctQuote != 0 {
		quoteChar := c
		var sb strings.Builder
		c = st.read()
		for c != -1 && c != quoteChar {
			if c == '\\' {
				escaped := st.read()
				if escaped == -1 {
					break
				}
				switch escaped {
				case 'n':
					c = '\n'
				case 't':
					c = '\t'
				case 'r':
					c = '\r'
				default:
					c = escaped
				}
			}
			sb.WriteByte(byte(c))
			c = st.read()
		}
		st.sval = sb.String()
		st.ttype = quoteChar
		return st.ttype
	}

	st.ttype = c
	return st.ttype
}
