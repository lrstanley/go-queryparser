// Copyright (c) Liam Stanley <me@liamstanley.io>. All rights reserved. Use
// of this source code is governed by the MIT license that can be found in
// the LICENSE file.

package queryparser

import (
	"reflect"
	"strings"
	"testing"
	"unicode"
)

type caseArgs struct {
	name    string
	input   string
	tokens  []tokenRef
	allowed []string
	query   *Query
}

var cases = []caseArgs{
	{
		name:  "quoted fields",
		input: `foo:"bar" bar:"baz baz1"`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"bar"`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "bar"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"baz baz1"`},
		},
		allowed: []string{"foo", "bar"},
		query: &Query{
			Raw: "",
			Filters: map[string][]string{
				"foo": {"bar"},
				"bar": {"baz baz1"},
			},
		},
	},
	{
		name:  "unquoted fields",
		input: `foo:1,2 bar:3`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenIDENT, lit: "1,2"},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "bar"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenIDENT, lit: "3"},
		},
		query: &Query{
			Raw: "",
			Filters: map[string][]string{
				"foo": {"1", "2"},
				"bar": {"3"},
			},
		},
	},
	{
		name:  "trailing",
		input: `foo:"bar" test`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"bar"`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test"},
		},
		query: &Query{
			Raw: "test",
			Filters: map[string][]string{
				"foo": {"bar"},
			},
		},
	},
	{
		name:  "trailing with single quote",
		input: `foo:'bar' test`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `'bar'`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test"},
		},
		query: &Query{
			Raw: "test",
			Filters: map[string][]string{
				"foo": {"bar"},
			},
		},
	},
	{
		name:  "trailing with single and inner double quote",
		input: `foo:'ba"r' test`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `'ba"r'`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test"},
		},
		query: &Query{
			Raw: "test",
			Filters: map[string][]string{
				"foo": {"bar"},
			},
		},
	},
	{
		name:  "trailing with random double quotes",
		input: `foo:"bar" test " :" a:"`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"bar"`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test"},
			{tok: tokenWS, lit: " "},
			{tok: tokenFIELD, lit: `" :"`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "a"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"`},
		},
		query: &Query{
			Raw: "test : ",
			Filters: map[string][]string{
				"foo": {"bar"},
				"a":   {},
			},
		},
	},
	{
		name:  "strip DefaultCut",
		input: `foo:"bar" te$st#!`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "foo"},
			{tok: tokenDELIM, lit: ":"},
			{tok: tokenFIELD, lit: `"bar"`},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test"},
		},
		query: &Query{
			Raw: "test",
			Filters: map[string][]string{
				"foo": {"bar"},
			},
		},
	},
	{
		name:  "text only",
		input: `test test1`,
		tokens: []tokenRef{
			{tok: tokenIDENT, lit: "test"},
			{tok: tokenWS, lit: " "},
			{tok: tokenIDENT, lit: "test1"},
		},
		query: &Query{
			Raw:     "test test1",
			Filters: map[string][]string{},
		},
	},
	{
		name:   "empty",
		input:  ``,
		tokens: []tokenRef{},
		query:  &Query{Filters: map[string][]string{}},
	},
}

func TestScanner(t *testing.T) {
	for _, tt := range cases {
		t.Run("scanner_"+tt.name, func(t *testing.T) {
			s := newScanner(tt.input)

			for _, valid := range tt.tokens {
				tr := s.nextToken()

				// Make sure both have had their fair share of cutsets.
				tr.lit = cutsetFunc(tr.lit, DefaultCut)
				valid.lit = cutsetFunc(valid.lit, DefaultCut)

				if tr.lit != valid.lit || tr.tok != valid.tok {
					t.Fatalf("expected %#v but got %#v", valid, tr)
				}
			}

			if tr := s.nextToken(); tr.tok != tokenEOF {
				t.Fatalf("expected EOF, got %#v", tr)
			}

			s.drain()
		})
	}
}

func TestParser(t *testing.T) {
	for _, tt := range cases {
		t.Run("parser_"+tt.name, func(t *testing.T) {
			p := New(tt.input, Options{Allowed: tt.allowed, CutFn: DefaultCut})
			qp := p.Parse()

			if !reflect.DeepEqual(tt.query, qp) {
				t.Fatalf("expected query %#v, but got %#v", tt.query, qp)
			}
		})
	}
}

func TestParserUnicode(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		allowed []string
		want    *Query // With DefaultCut.
		wantRaw *Query // Without a CutFn.
	}{
		{
			name:    "swedish raw",
			input:   "letar efter söndriga saker",
			want:    &Query{Raw: "letar efter söndriga saker", Filters: map[string][]string{}},
			wantRaw: &Query{Raw: "letar efter söndriga saker", Filters: map[string][]string{}},
		},
		{
			name:    "leading non-ascii with trailing filter",
			input:   "ñandú kind:file",
			want:    &Query{Raw: "ñandú ", Filters: map[string][]string{"kind": {"file"}}},
			wantRaw: &Query{Raw: "ñandú ", Filters: map[string][]string{"kind": {"file"}}},
		},
		{
			name:    "filter values",
			input:   `tag:niño,år tag:"söndriga saker" tail`,
			want:    &Query{Raw: "tail", Filters: map[string][]string{"tag": {"niño", "år", "söndriga saker"}}},
			wantRaw: &Query{Raw: "tail", Filters: map[string][]string{"tag": {"niño", "år", "söndriga saker"}}},
		},
		{
			name:    "filter name is case insensitive",
			input:   "GRÖßE:10 x",
			allowed: []string{"größe"},
			want:    &Query{Raw: "x", Filters: map[string][]string{"größe": {"10"}}},
			wantRaw: &Query{Raw: "x", Filters: map[string][]string{"größe": {"10"}}},
		},
		{
			name:    "combining marks",
			input:   "nin\u0303o:sen\u0303or हिन्दी",
			want:    &Query{Raw: "हिन्दी", Filters: map[string][]string{"nin\u0303o": {"sen\u0303or"}}},
			wantRaw: &Query{Raw: "हिन्दी", Filters: map[string][]string{"nin\u0303o": {"sen\u0303or"}}},
		},
		{
			name:    "ideographic space",
			input:   "場所:東京\u3000大阪\u3000京都",
			want:    &Query{Raw: "大阪 京都", Filters: map[string][]string{"場所": {"東京"}}},
			wantRaw: &Query{Raw: "大阪\u3000京都", Filters: map[string][]string{"場所": {"東京"}}},
		},
		{
			name:    "newlines",
			input:   "foo:bar\r\none\r\ntwo",
			want:    &Query{Raw: "one two", Filters: map[string][]string{"foo": {"bar"}}},
			wantRaw: &Query{Raw: "one\r\ntwo", Filters: map[string][]string{"foo": {"bar"}}},
		},
		{
			name:    "symbols",
			input:   "hi ❤\ufe0f there",
			want:    &Query{Raw: "hi there", Filters: map[string][]string{}},
			wantRaw: &Query{Raw: "hi ❤\ufe0f there", Filters: map[string][]string{}},
		},
		{
			name:    "control characters",
			input:   "a\x01b \"c\x01d\" e",
			want:    &Query{Raw: "ab cd e", Filters: map[string][]string{}},
			wantRaw: &Query{Raw: "a\x01b \"c\x01d\" e", Filters: map[string][]string{}},
		},
		{
			name:    "invalid utf-8",
			input:   "a\xffb c",
			want:    &Query{Raw: "ab c", Filters: map[string][]string{}},
			wantRaw: &Query{Raw: "a\xffb c", Filters: map[string][]string{}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := New(tt.input, Options{Allowed: tt.allowed, CutFn: DefaultCut}).Parse(); !reflect.DeepEqual(tt.want, got) {
				t.Errorf("DefaultCut: expected query %#v, but got %#v", tt.want, got)
			}
			if got := New(tt.input, Options{Allowed: tt.allowed}).Parse(); !reflect.DeepEqual(tt.wantRaw, got) {
				t.Errorf("no CutFn: expected query %#v, but got %#v", tt.wantRaw, got)
			}
		})
	}
}

// TestCutFnComma makes sure that values aren't split if CutFn excludes commas.
func TestCutFnComma(t *testing.T) {
	got := New(`foo:a,b,"c d"`, Options{CutFn: func(r rune) bool { return !unicode.IsLetter(r) }}).Parse()
	if want := []string{"abcd"}; !reflect.DeepEqual(got.Filters["foo"], want) {
		t.Fatalf("expected %q, but got %q", want, got.Filters["foo"])
	}
}

// TestCutFnWhitespace makes sure that a CutFn which excludes regular spaces
// doesn't get them added back in place of other whitespace.
func TestCutFnWhitespace(t *testing.T) {
	got := New("a\nb c", Options{CutFn: unicode.IsSpace}).Parse().Raw
	if got != "abc" {
		t.Fatalf("expected %q, but got %q", "abc", got)
	}
}

func TestGetOne(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "missing", input: "bar", want: ""},
		{name: "last value", input: "foo:a,b foo:c", want: "c"},
		{name: "value fully cut", input: "foo:$", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse(tt.input).GetOne("foo"); got != tt.want {
				t.Fatalf("expected %q, but got %q", tt.want, got)
			}
		})
	}
}

func TestAllowed(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  *Query
	}{
		{name: "case insensitive", input: "STATUS:x", want: &Query{Filters: map[string][]string{"status": {"x"}}}},
		{name: "not allowed", input: "foo:x", want: &Query{Raw: "foo:x", Filters: map[string][]string{}}},
		// Equal to "status" under unicode case folding, but not when lowercased,
		// so it wouldn't be found by Query.Get("status").
		{name: "case folding only", input: "\u017ftatus:x", want: &Query{Raw: "\u017ftatus:x", Filters: map[string][]string{}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := New(tt.input, Options{Allowed: []string{"Status"}, CutFn: DefaultCut}).Parse()
			if !reflect.DeepEqual(tt.want, got) {
				t.Fatalf("expected query %#v, but got %#v", tt.want, got)
			}
		})
	}
}

func TestValueLists(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    *Query // With DefaultCut.
		wantRaw *Query // Without a CutFn.
	}{
		{
			name:    "quoted items",
			input:   `foo:"a b","c d",'e f' tail`,
			want:    &Query{Raw: "tail", Filters: map[string][]string{"foo": {"a b", "c d", "e f"}}},
			wantRaw: &Query{Raw: "tail", Filters: map[string][]string{"foo": {"a b", "c d", "e f"}}},
		},
		{
			name:    "mixed items",
			input:   `foo:a,"b c",d bar:"e f",g`,
			want:    &Query{Filters: map[string][]string{"foo": {"a", "b c", "d"}, "bar": {"e f", "g"}}},
			wantRaw: &Query{Filters: map[string][]string{"foo": {"a", "b c", "d"}, "bar": {"e f", "g"}}},
		},
		{
			name:    "comma within quotes",
			input:   `foo:"a,b",c`,
			want:    &Query{Filters: map[string][]string{"foo": {"a", "b", "c"}}},
			wantRaw: &Query{Filters: map[string][]string{"foo": {"a,b", "c"}}},
		},
		{
			name:    "empty items",
			input:   `foo:,a,,b, bar:,`,
			want:    &Query{Filters: map[string][]string{"foo": {"a", "b"}, "bar": {}}},
			wantRaw: &Query{Filters: map[string][]string{"foo": {"a", "b"}, "bar": {}}},
		},
		{
			name:    "stray quote after comma",
			input:   `foo:a,'b c bar:d`,
			want:    &Query{Raw: "c ", Filters: map[string][]string{"foo": {"a", "b"}, "bar": {"d"}}},
			wantRaw: &Query{Raw: "c ", Filters: map[string][]string{"foo": {"a", "b"}, "bar": {"d"}}},
		},
		{
			name:    "quotes after comma in raw text",
			input:   `it,'s foo:a`,
			want:    &Query{Raw: "it,s ", Filters: map[string][]string{"foo": {"a"}}},
			wantRaw: &Query{Raw: "it,'s ", Filters: map[string][]string{"foo": {"a"}}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse(tt.input); !reflect.DeepEqual(tt.want, got) {
				t.Errorf("DefaultCut: expected query %#v, but got %#v", tt.want, got)
			}
			if got := New(tt.input, Options{}).Parse(); !reflect.DeepEqual(tt.wantRaw, got) {
				t.Errorf("no CutFn: expected query %#v, but got %#v", tt.wantRaw, got)
			}
		})
	}
}

func TestDefaultCutInvisible(t *testing.T) {
	for _, r := range []rune{'\u200b', '\u200c', '\u200d', '\u200e', '\u202e', '\u2066', '\ufeff', '\x00'} {
		if !DefaultCut(r) {
			t.Errorf("expected %U to be stripped", r)
		}
	}
}

func TestAddZeroQuery(t *testing.T) {
	var q Query
	q.Add("Foo", "a,b")
	q.Add("foo", `"c,d"`)

	if got, _ := q.Get("foo"); !reflect.DeepEqual(got, []string{"a", "b", "c,d"}) {
		t.Fatalf("unexpected values: %q", got)
	}
}

func TestString(t *testing.T) {
	q := Parse("b:z,y hello a:1 world")

	if got, want := q.String(), `a:"1" b:"y" b:"z" hello world`; got != want {
		t.Fatalf("expected %q, but got %q", want, got)
	}

	// The original order must be kept.
	if got := q.GetOne("b"); got != "y" {
		t.Fatalf("expected String to not modify the query, but last value is now %q", got)
	}
}

func FuzzParser(f *testing.F) {
	for _, tt := range cases {
		f.Add(tt.input)
	}
	f.Add("letar efter söndriga saker")
	f.Add("a\x01b\n\u3000\xff 😀")
	f.Add(`a::b: "c\"d":'e' f:"g","h" : `)

	f.Fuzz(func(t *testing.T, input string) {
		// With no usable filter names (spaces aren't valid in names), and nothing
		// being cut, the input must be passed through untouched.
		if got := New(input, Options{Allowed: []string{" "}}).Parse().Raw; got != input {
			t.Fatalf("expected raw text %q, but got %q", input, got)
		}

		// Nothing that DefaultCut strips can end up in the results.
		q := Parse(input)
		if strings.IndexFunc(q.Raw, DefaultCut) != -1 {
			t.Fatalf("raw text %q of %q contains excluded characters", q.Raw, input)
		}
		for key, vals := range q.Filters {
			if !q.Has(key) || !isIdent(key) {
				t.Fatalf("invalid filter name %q from %q", key, input)
			}
			for _, val := range vals {
				if val == "" || strings.IndexFunc(val, DefaultCut) != -1 {
					t.Fatalf("invalid value %q for filter %q from %q", val, key, input)
				}
			}
			q.GetOne(key)
		}
		_ = q.String()
	})
}

func BenchmarkParse(b *testing.B) {
	benchmarks := []struct {
		name  string
		input string
	}{
		{name: "typical", input: `Hello World tags:example,world foo:"something quoted" author:lrstanley`},
		// These must scale linearly, as the input is usually untrusted.
		{name: "many words", input: strings.Repeat("a ", 1<<15)},
		{name: "many quotes", input: "a:" + strings.Repeat(`""`, 1<<15)},
		{name: "many values", input: "a:" + strings.Repeat(`b,"c",`, 1<<13)},
		{name: "many values with long name", input: strings.Repeat("A", 1<<15) + ":" + strings.Repeat(",", 1<<15)},
		{name: "many filters", input: strings.Repeat("a:b ", 1<<14)},
	}

	for _, bb := range benchmarks {
		b.Run(bb.name, func(b *testing.B) {
			b.SetBytes(int64(len(bb.input)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				Parse(bb.input)
			}
		})
	}
}
