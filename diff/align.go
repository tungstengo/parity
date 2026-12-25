package diff

import "strings"

// gap is a stretch where two lists differ: the items a[a0:a1] stand where
// b[b0:b1] do. Everything between two gaps is the same on both sides.
type gap struct{ a0, a1, b0, b1 int }

// gaps finds where lists of n and m items differ, given which items are the
// same, so that one item put in front is one difference and not one for
// every item it moved. same is asked for at most limit items a side, past
// the start and the end both lists share; a longer stretch is one gap.
func gaps(n, m, limit int, same func(i, j int) bool) (out []gap, matched int) {
	start := 0
	for start < n && start < m && same(start, start) {
		start++
	}
	endA, endB := n, m
	for endA > start && endB > start && same(endA-1, endB-1) {
		endA, endB = endA-1, endB-1
	}
	matched = start + n - endA
	if start == endA && start == endB {
		return nil, matched
	}
	rows, cols := endA-start, endB-start
	if rows > limit || cols > limit {
		return []gap{{start, endA, start, endB}}, matched
	}

	// The longest run of shared items, counted from the end.
	eq := make([]bool, rows*cols)
	best := make([]int, (rows+1)*(cols+1))
	at := func(i, j int) int { return i*(cols+1) + j }
	for i := rows - 1; i >= 0; i-- {
		for j := cols - 1; j >= 0; j-- {
			if same(start+i, start+j) {
				eq[i*cols+j] = true
				best[at(i, j)] = best[at(i+1, j+1)] + 1
				continue
			}
			best[at(i, j)] = max(best[at(i+1, j)], best[at(i, j+1)])
		}
	}

	matched += best[0]
	i, j, i0, j0 := 0, 0, 0, 0
	flush := func() {
		if i > i0 || j > j0 {
			out = append(out, gap{start + i0, start + i, start + j0, start + j})
		}
	}
	for i < rows && j < cols {
		switch {
		case eq[i*cols+j]:
			flush()
			i, j = i+1, j+1
			i0, j0 = i, j
		case best[at(i+1, j)] >= best[at(i, j+1)]:
			i++
		default:
			j++
		}
	}
	i, j = rows, cols
	flush()
	return out, matched
}

// maxLines caps the lines of a text that are lined up with the other's.
const maxLines = 1000

// Text compares two texts line by line and returns one line per difference,
// numbered from 1: by the old text's lines, and the new one's for a line
// only it has.
func Text(oldText, newText string) []string {
	a, b := strings.Split(oldText, "\n"), strings.Split(newText, "\n")
	c := comparer{}
	out, _ := gaps(len(a), len(b), maxLines, func(i, j int) bool { return a[i] == b[j] })
	for _, g := range out {
		paired := min(g.a1-g.a0, g.b1-g.b0)
		for k := range paired {
			o, n := describePair(a[g.a0+k], b[g.b0+k])
			c.line(g.a0+k, "old %s, new %s", o, n)
		}
		for i := g.a0 + paired; i < g.a1; i++ {
			c.line(i, "missing in new (old %s)", describe(a[i]))
		}
		for j := g.b0 + paired; j < g.b1; j++ {
			c.line(j, "only in new (%s)", describe(b[j]))
		}
	}
	return c.diffs
}
