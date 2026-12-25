// Package diff finds structural differences between two JSON documents.
package diff

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"slices"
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
	// What follows the document is part of the answer, and no client reads
	// past it.
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("more after the end of the document")
	}
	return v, nil
}

// JSON compares two decoded documents and returns one line per difference,
// in document order. Locations matching any path in ignore are skipped.
// Array order matters: an array holding the same items in another order is
// one difference, naming the new order.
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

func (c *comparer) line(index int, msg string, args ...any) {
	c.diffs = append(c.diffs, fmt.Sprintf("line %d: ", index+1)+fmt.Sprintf(msg, args...))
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
			o, n := describePair(a, b)
			c.add(loc, "old %s, new %s", o, n)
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
	} else if order := c.reordered(loc, a, b); order != nil {
		// The same items in another order: one line, not one per field of
		// every item that moved.
		c.add(loc, "same items in a different order (new order, by old position: %s)", positions(order))
		return
	}

	at := func(i int) []step { return append(loc[:len(loc):len(loc)], step{index: i}) }
	differ, matched := gaps(len(a), len(b), maxReorder, func(i, j int) bool { return c.equal(at(i), a[i], b[j]) })
	if len(a) == len(b) {
		// Items that changed where they stand read best place by place;
		// lined up they are only where some came and others went.
		inPlace := 0
		for i := range a {
			if c.equal(at(i), a[i], b[i]) {
				inPlace++
			}
		}
		mixed := slices.ContainsFunc(differ, func(g gap) bool { return g.a0 < g.a1 && g.b0 < g.b1 })
		if mixed || inPlace >= matched {
			differ = []gap{{0, len(a), 0, len(b)}}
		}
	}

	// An item is named by its place in the old list, one only the new list
	// has by its place there.
	for _, g := range differ {
		paired := min(g.a1-g.a0, g.b1-g.b0)
		for k := range paired {
			c.compare(at(g.a0+k), a[g.a0+k], b[g.b0+k])
		}
		for i := g.a0 + paired; i < g.a1; i++ {
			if !c.ignored(at(i)) {
				c.add(at(i), "missing in new (old %s)", brief(a[i]))
			}
		}
		for j := g.b0 + paired; j < g.b1; j++ {
			if !c.ignored(at(j)) {
				c.add(at(j), "only in new (%s)", brief(b[j]))
			}
		}
	}
}

// maxReorder caps the arrays checked for a reordering or lined up: both
// compare every item with every other.
const maxReorder = 200

// reordered returns, when b holds exactly a's items in another order, the
// old position of each of b's items; else nil. Items are compared as the
// rest of the document is, ignored paths left out.
func (c *comparer) reordered(loc []step, a, b []any) []int {
	if len(a) < 2 || len(a) > maxReorder {
		return nil
	}
	used := make([]bool, len(a))
	order := make([]int, len(b))
	moved := false
	for j, bv := range b {
		found := -1
		for i, av := range a {
			if !used[i] && c.equal(append(loc[:len(loc):len(loc)], step{index: j}), av, bv) {
				found = i
				break
			}
		}
		if found < 0 {
			return nil
		}
		used[found] = true
		order[j] = found
		moved = moved || found != j
	}
	if !moved {
		return nil
	}
	return order
}

// equal reports whether two values have no difference at loc.
func (c *comparer) equal(loc []step, a, b any) bool {
	sub := comparer{ignore: c.ignore}
	sub.compare(loc, a, b)
	return len(sub.diffs) == 0
}

// positions renders an order as "1, 0, 2", the first 10 of a long one.
func positions(order []int) string {
	var buf bytes.Buffer
	for i, p := range order {
		if i == 10 {
			fmt.Fprintf(&buf, ", … %d more", len(order)-10)
			break
		}
		if i > 0 {
			buf.WriteString(", ")
		}
		fmt.Fprint(&buf, p)
	}
	return buf.String()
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

// brief is describe with an object or array written out, to tell which item
// of a list it is.
func brief(v any) string {
	switch v.(type) {
	case map[string]any, []any:
		if out, err := json.Marshal(v); err == nil {
			return shorten(string(out))
		}
	}
	return describe(v)
}

// describePair renders two values that differ. Two long texts that begin
// alike are shown from shortly before the first difference, which their
// first 80 characters would not show.
func describePair(a, b any) (string, string) {
	o, oldText := a.(string)
	n, newText := b.(string)
	if !oldText || !newText {
		return describe(a), describe(b)
	}
	x, y := []rune(o), []rune(n)
	at := 0
	for at < len(x) && at < len(y) && x[at] == y[at] {
		at++
	}
	if at < limit/2 {
		return describe(a), describe(b)
	}
	from := at - limit/4
	return "..." + describe(string(x[from:])), "..." + describe(string(y[from:]))
}

// limit is how many characters of a value a difference shows.
const limit = 80

func shorten(s string) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	return string(r[:limit-3]) + "..."
}
