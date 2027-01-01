// Copyright (c) Liam Stanley <me@liamstanley.io>. All rights reserved. Use
// of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package queryparser

import (
	"strings"
	"unicode"
)

// Options allow the adjustment of allowed filters and characters.
type Options struct {
	// CutFn allows excluding specific characters from being allowed within
	// the filter fields. When the function returns true on a rune, it will
	// be excluded from the filter field. Excluded whitespace (e.g. newlines) is
	// replaced with a regular space, unless that is excluded as well, so the
	// words around it aren't joined together.
	CutFn func(rune) bool
	// Allowed is a slice of allowed filter names. If no allowed filter names
	// are provided, all are considered allowed.
	Allowed []string
}

// Parser represents a parser.
type Parser struct {
	s   *scanner
	opt *Options

	buf []tokenRef
}

// New returns a new instance of Parser. Make sure Parser.Parse() is called
// or this will leak goroutines.
func New(query string, opt Options) *Parser {
	return &Parser{s: newScanner(query), opt: &opt}
}

// Parse is a higher level helper method to return a query from a query string.
func Parse(query string) *Query {
	return New(query, Options{CutFn: DefaultCut}).Parse()
}

// scan returns the next token from the underlying scanner.
// If a token has been unscanned then read that instead.
func (p *Parser) scan() (tr tokenRef) {
	// If we have a token on the buffer, then return it.
	if len(p.buf) > 0 {
		// Pop first item off the buffer.
		tr = p.buf[0]
		copy(p.buf, p.buf[1:])
		p.buf = p.buf[:len(p.buf)-1]
		return tr
	}

	// Otherwise read the next token from the scanner.
	tr = p.s.nextToken()
	return tr
}

// unscan pushes provided token/literal back onto the buffer.
func (p *Parser) unscan(tr tokenRef) {
	p.buf = append(p.buf, tr)
}

// accept scans if the provided token matches, otherwise unscans.
func (p *Parser) accept(tok token) bool {
	tr := p.scan()
	if tr.tok == tok {
		return true
	}

	p.unscan(tr)
	return false
}

// Parse parses the input query and returns a new instance of Query if there
// were no errors.
func (p *Parser) Parse() *Query {
	defer p.s.drain()

	qp := &Query{Filters: make(map[string][]string)}
	var raw strings.Builder

	for {
		tr := p.scan()

		switch tr.tok {
		case tokenIDENT:
			p.scanField(tr, qp, &raw)
		case tokenEOF:
			qp.Raw = raw.String()
			if p.opt.CutFn != nil {
				qp.Raw = cutsetFunc(qp.Raw, p.opt.CutFn)
				qp.Raw = stripDuplicateWS(qp.Raw)
			}
			return qp
		case tokenDELIM, tokenFIELD, tokenWS:
			raw.WriteString(tr.lit)
		}
	}
}

// isAllowed returns true if name is an allowed filter name. Names are compared
// the same way as Query looks them up, so an allowed filter can always be found
// under the name that was allowed.
func (p *Parser) isAllowed(name string) bool {
	if len(p.opt.Allowed) == 0 {
		return true
	}

	name = strings.ToLower(name)
	for _, allowed := range p.opt.Allowed {
		if strings.ToLower(allowed) == name { //nolint:gocritic // EqualFold matches names that Query can't look up.
			return true
		}
	}
	return false
}

// scanField scans a filter starting at ident, and adds it to qp. If it isn't a
// (permitted) filter, ident is written to raw instead.
func (p *Parser) scanField(ident tokenRef, qp *Query, raw *strings.Builder) {
	if !isIdent(ident.lit) || !p.isAllowed(ident.lit) {
		raw.WriteString(ident.lit)
		return
	}

	delim := p.scan()
	if delim.tok != tokenDELIM {
		raw.WriteString(ident.lit)
		p.unscan(delim)
		return
	}

	field := p.scan()
	if field.tok != tokenFIELD && field.tok != tokenIDENT {
		raw.WriteString(ident.lit)
		p.unscan(delim)
		p.unscan(field)
		return
	}

	// Chomp all trailing fields. Each item of a comma separated list is handled
	// on its own, as every item can be quoted.
	var vals []string
	var value strings.Builder
	for ; field.tok == tokenFIELD || field.tok == tokenIDENT; field = p.scan() {
		lit := field.lit
		if p.opt.CutFn != nil {
			lit = cutsetFunc(lit, p.opt.CutFn)
		}

		if field.tok == tokenIDENT {
			items := strings.Split(lit, ",")
			for _, item := range items[:len(items)-1] {
				value.WriteString(item)
				vals = append(vals, splitValue(value.String())...)
				value.Reset()
			}
			lit = items[len(items)-1]
		}
		value.WriteString(lit)
	}
	qp.add(ident.lit, append(vals, splitValue(value.String())...))
	p.unscan(field)

	// Chomp trailing whitespaces if there are any.
	_ = p.accept(tokenWS)
}

// cutsetFunc removes all runes from input which cutFn returns true for. See
// Options.CutFn for how whitespace is handled.
func cutsetFunc(input string, cutFn func(rune) bool) string {
	return strings.Map(func(r rune) rune {
		switch {
		case !cutFn(r):
			return r
		case isWhitespace(r) && !cutFn(' '):
			return ' '
		default:
			return -1
		}
	}, input)
}

// DefaultCut is the default cut function, which allowed stripping out potentially
// unwanted characters from filter fields and raw text. Only allows
// " _,-.:A-Za-z0-9" (or unicode equivalents, including combining marks). Format
// characters, like zero-width joiners and text direction overrides, are stripped.
//
// As quotes are stripped as well, they don't prevent a filter value from being
// split by commas: foo:"a,b" is the same as foo:a,b.
func DefaultCut(r rune) (strip bool) {
	return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != ' ' && r != '\t' &&
		r != '_' && r != ',' && r != '-' && r != '.' && r != ':' && !isMark(r)
}

func stripDuplicateWS(val string) string {
	for strings.Contains(val, "  ") {
		val = strings.ReplaceAll(val, "  ", " ")
	}

	return val
}
