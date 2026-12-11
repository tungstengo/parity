package diff

import (
	"fmt"
	"strconv"
	"strings"
)

// Path is a parsed JSONPath subset used to ignore parts of a document:
//
//	$.a.b       child keys
//	$..id       any "id" key at any depth
//	$.items[*]  every array element (also $.items.*)
//	$.items[0]  one array element
type Path struct {
	raw  string
	segs []seg
}

type segKind int

const (
	segKey segKind = iota
	segIndex
	segWildcard
	segDescend // ".." — zero or more segments
)

type seg struct {
	kind  segKind
	key   string
	index int
}

// ParsePath parses a path such as "$..created_at" or "$.props.head".
func ParsePath(raw string) (Path, error) {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "$") {
		return Path{}, fmt.Errorf("path %q must start with $", raw)
	}
	s = s[1:]

	var segs []seg
	for len(s) > 0 {
		switch {
		case strings.HasPrefix(s, ".."):
			segs = append(segs, seg{kind: segDescend})
			s = s[2:]
			name, rest := readName(s)
			if name == "" && !strings.HasPrefix(rest, "[") {
				return Path{}, fmt.Errorf("path %q: .. must be followed by a key or [", raw)
			}
			if name != "" {
				segs = append(segs, nameSeg(name))
			}
			s = rest
		case s[0] == '.':
			name, rest := readName(s[1:])
			if name == "" {
				return Path{}, fmt.Errorf("path %q: empty key", raw)
			}
			segs = append(segs, nameSeg(name))
			s = rest
		case s[0] == '[':
			end := strings.IndexByte(s, ']')
			if end < 0 {
				return Path{}, fmt.Errorf("path %q: missing ]", raw)
			}
			inner := strings.Trim(s[1:end], `'"`)
			switch n, err := strconv.Atoi(inner); {
			case inner == "*":
				segs = append(segs, seg{kind: segWildcard})
			case err == nil:
				segs = append(segs, seg{kind: segIndex, index: n})
			default:
				segs = append(segs, seg{kind: segKey, key: inner})
			}
			s = s[end+1:]
		default:
			return Path{}, fmt.Errorf("path %q: unexpected %q", raw, s[:1])
		}
	}

	return Path{raw: raw, segs: segs}, nil
}

// ParsePaths parses every path in raw.
func ParsePaths(raw []string) ([]Path, error) {
	paths := make([]Path, 0, len(raw))
	for _, r := range raw {
		p, err := ParsePath(r)
		if err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}

func (p Path) String() string { return p.raw }

func readName(s string) (name, rest string) {
	i := strings.IndexAny(s, ".[")
	if i < 0 {
		return s, ""
	}
	return s[:i], s[i:]
}

func nameSeg(name string) seg {
	if name == "*" {
		return seg{kind: segWildcard}
	}
	return seg{kind: segKey, key: name}
}

// step is one element of a concrete location inside a document: an object
// key or an array index.
type step struct {
	key   string
	index int
	isKey bool
}

// matches reports whether the concrete location loc matches p.
func (p Path) matches(loc []step) bool {
	return matchSegs(p.segs, loc)
}

func matchSegs(segs []seg, loc []step) bool {
	if len(segs) == 0 {
		return len(loc) == 0
	}

	head, tail := segs[0], segs[1:]
	if head.kind == segDescend {
		for i := 0; i <= len(loc); i++ {
			if matchSegs(tail, loc[i:]) {
				return true
			}
		}
		return false
	}

	if len(loc) == 0 {
		return false
	}

	l := loc[0]
	switch head.kind {
	case segKey:
		if !l.isKey || l.key != head.key {
			return false
		}
	case segIndex:
		if l.isKey || l.index != head.index {
			return false
		}
	}
	return matchSegs(tail, loc[1:])
}

func format(loc []step) string {
	var b strings.Builder
	b.WriteByte('$')
	for _, s := range loc {
		if !s.isKey {
			fmt.Fprintf(&b, "[%d]", s.index)
			continue
		}
		if isIdent(s.key) {
			b.WriteByte('.')
			b.WriteString(s.key)
		} else {
			fmt.Fprintf(&b, "[%q]", s.key)
		}
	}
	return b.String()
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		word := r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		if !word {
			return false
		}
	}
	return true
}
