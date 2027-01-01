// Copyright (c) Liam Stanley <me@liamstanley.io>. All rights reserved. Use
// of this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Package queryparser parses a common "q" http GET variable to look for text
// filters, which can be used for advanced searching. For example:
//
//	Hello World tags:example,world foo:"something quoted" author:lrstanley
//
// go-queryparser also strips out not very safe/useful characters by default.
// See the DefaultCut function for details (and New() for how you can do this
// yourself.)
package queryparser

import (
	"sort"
	"strings"
)

// Query represents filtered input.
type Query struct {
	// Raw is the raw (trailing) text of items that weren't filters.
	Raw string
	// Contains the parsed filters
	Filters map[string][]string
}

// Add adds a filter manually. Unless val is quoted, it's split by commas into
// multiple values.
func (q *Query) Add(key, val string) {
	q.add(key, splitValue(val))
}

// add adds already split values to a filter. The filter is added even if there
// are no values.
func (q *Query) add(key string, vals []string) {
	key = strings.ToLower(key)
	if q.Filters == nil {
		q.Filters = make(map[string][]string)
	}
	if _, ok := q.Filters[key]; !ok {
		q.Filters[key] = make([]string, 0, len(vals))
	}

	q.Filters[key] = append(q.Filters[key], vals...)
}

// splitValue returns the text within the quotes if val is quoted, otherwise all
// non-empty items separated by commas.
func splitValue(val string) []string {
	val = stripDuplicateWS(val)

	if strings.HasPrefix(val, `"`) {
		return []string{strings.Trim(val, `"`)}
	}
	if strings.HasPrefix(val, `'`) {
		return []string{strings.Trim(val, `'`)}
	}
	return strings.FieldsFunc(val, func(r rune) bool {
		return r == ','
	})
}

// Has returns true if there is a filter matching the given name.
func (q *Query) Has(key string) (exists bool) {
	_, exists = q.Filters[strings.ToLower(key)]
	return exists
}

// Get returns the results of the filter if it exists, and if it successfully
// found a result.
func (q *Query) Get(key string) (results []string, ok bool) {
	results, ok = q.Filters[strings.ToLower(key)]
	return results, ok
}

// GetOne returns the last known result for the filter, if it exists. Useful
// if you only want a user to define a filter once. The resulting string
// is empty if no filter of that key was found, or if it has no values.
func (q *Query) GetOne(key string) string {
	results, _ := q.Get(key)

	if len(results) == 0 {
		return ""
	}

	out := results[len(results)-1]

	return out
}

// String will return a string representation of the query, however all filters
// will be sorted alphabetically, and the raw text will be placed at the end
// of the string.
func (q *Query) String() string {
	skeys := make([]string, 0, len(q.Filters))
	for key := range q.Filters {
		skeys = append(skeys, key)
	}
	sort.Strings(skeys)

	var out strings.Builder
	for _, key := range skeys {
		// Sort a copy, as GetOne depends on the original order.
		vals := append([]string(nil), q.Filters[key]...)
		sort.Strings(vals)

		for _, val := range vals {
			out.WriteString(key + `:"` + val + `" `)
		}
	}
	out.WriteString(q.Raw)

	return strings.TrimSpace(out.String())
}
