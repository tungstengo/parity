// Package diff finds structural differences between two JSON documents.
package diff

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
)

// Decode parses JSON keeping numbers exact, so 1 and 1.0 compare equal but
// large IDs do not lose precision.
func Decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// JSON compares two decoded documents and returns one line per difference,
// in document order. Locations matching any path in ignore are skipped.
// Array order matters.
func JSON(oldDoc, newDoc any, ignore []Path) []string {
	c := comparer{ignore: ignore}
	c.compare(nil, oldDoc, newDoc)
	return c.diffs
}

type comparer struct {
	ignore []Path
	diffs  []string
}

func (c *comparer) ignored(loc []step) bool {
	for _, p := range c.ignore {
		if p.matches(loc) {
			return true
		}
	}
	return false
}

func (c *comparer) add(loc []step, msg string, args ...any) {
	c.diffs = append(c.diffs, format(loc)+": "+fmt.Sprintf(msg, args...))
}

func (c *comparer) compare(loc []step, a, b any) {
	if c.ignored(loc) {
		return
	}

	switch av := a.(type) {
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok {
			c.add(loc, "old %s, new %s", describe(a), describe(b))
			return
		}
		c.compareObjects(loc, av, bv)
	case []any:
		bv, ok := b.([]any)
		if !ok {
			c.add(loc, "old %s, new %s", describe(a), describe(b))
			return
		}
		c.compareArrays(loc, av, bv)
	default:
		if !scalarEqual(a, b) {
			c.add(loc, "old %s, new %s", describe(a), describe(b))
		}
	}
}

func (c *comparer) compareObjects(loc []step, a, b map[string]any) {
	keys := make([]string, 0, len(a)+len(b))
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	for _, k := range keys {
		child := append(loc[:len(loc):len(loc)], step{key: k, isKey: true})
		if c.ignored(child) {
			continue
		}

		av, inOld := a[k]
		bv, inNew := b[k]
		switch {
		case !inNew:
			c.add(child, "missing in new (old %s)", describe(av))
		case !inOld:
			c.add(child, "only in new (%s)", describe(bv))
		default:
			c.compare(child, av, bv)
		}
	}
}

func (c *comparer) compareArrays(loc []step, a, b []any) {
	if len(a) != len(b) {
		c.add(loc, "old %d items, new %d items", len(a), len(b))
	}

	for i := range min(len(a), len(b)) {
		c.compare(append(loc[:len(loc):len(loc)], step{index: i}), a[i], b[i])
	}
}

func scalarEqual(a, b any) bool {
	an, aok := a.(json.Number)
	bn, bok := b.(json.Number)
	if aok && bok {
		x, xok := new(big.Rat).SetString(an.String())
		y, yok := new(big.Rat).SetString(bn.String())
		if xok && yok {
			return x.Cmp(y) == 0
		}
		return an == bn
	}
	return a == b
}

// describe renders a value for a diff line, shortened so one line stays
// readable.
func describe(v any) string {
	switch t := v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return fmt.Sprintf("object with %d keys", len(t))
	case []any:
		return fmt.Sprintf("array with %d items", len(t))
	case string:
		return shorten(fmt.Sprintf("%q", t))
	case json.Number:
		return t.String()
	default:
		return shorten(fmt.Sprint(t))
	}
}

func shorten(s string) string {
	const limit = 80
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-3]) + "..."
}
