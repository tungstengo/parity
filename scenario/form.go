package scenario

import (
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// formsAsWritten gives the form fields that are numbers, true or false in
// YAML the text they have in the file. YAML would read 12.50 as 12.5 and
// 01234 as 668, and a form sends text.
func (s *Scenario) formsAsWritten(data []byte) error {
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return err
	}
	for _, doc := range file.Docs {
		w := written{anchors: map[string]ast.Node{}}
		ast.Walk(w, doc)
		steps, _ := w.resolve(w.field(doc.Body, "steps")).(*ast.SequenceNode)
		if steps == nil {
			continue
		}
		for i, step := range steps.Values {
			if i < len(s.Steps) && s.Steps[i].Form != nil {
				w.texts(w.field(step, "form"), s.Steps[i].Form)
			}
		}
	}
	return nil
}

// written reads values out of a parsed file, with its anchors by name.
type written struct{ anchors map[string]ast.Node }

func (w written) Visit(n ast.Node) ast.Visitor {
	if a, ok := n.(*ast.AnchorNode); ok {
		w.anchors[a.Name.String()] = a.Value
	}
	return w
}

// resolve is the node behind an anchor (&name), a tag (!!str) or an alias
// (*name).
func (w written) resolve(n ast.Node) ast.Node {
	for range 100 { // an alias may name another; none may go round
		switch t := n.(type) {
		case *ast.AnchorNode:
			n = t.Value
		case *ast.TagNode:
			n = t.Value
		case *ast.AliasNode:
			n = w.anchors[t.Value.String()]
		default:
			return n
		}
	}
	return nil
}

func (w written) entries(n ast.Node) []*ast.MappingValueNode {
	switch t := w.resolve(n).(type) {
	case *ast.MappingNode:
		return t.Values
	case *ast.MappingValueNode:
		return []*ast.MappingValueNode{t}
	}
	return nil
}

func (w written) field(n ast.Node, name string) ast.Node {
	for _, e := range w.entries(n) {
		if e.Key.GetToken().Value == name {
			return e.Value
		}
	}
	return nil
}

// texts writes the numbers and booleans of the mapping n into form, those of
// a mapping merged with << first, as its own keys win.
func (w written) texts(n ast.Node, form map[string]string) {
	for _, e := range w.entries(n) {
		if e.Key.IsMergeKey() {
			w.texts(e.Value, form)
		}
	}
	for _, e := range w.entries(n) {
		switch v := w.resolve(e.Value).(type) {
		case *ast.IntegerNode, *ast.FloatNode, *ast.BoolNode, *ast.InfinityNode, *ast.NanNode:
			form[e.Key.GetToken().Value] = v.GetToken().Value
		}
	}
}
