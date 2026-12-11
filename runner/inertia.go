package runner

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"

	"github.com/tungstengo/parity/diff"
)

// pageFromHTML returns the Inertia page object embedded in an HTML document,
// or nil when there is none. It reads both layouts Inertia uses:
//
//	<div id="app" data-page="{...}">                           (Inertia v1/v2, Laravel PHP)
//	<script data-page="app" type="application/json">{...}</script>  (Inertia v3, Laravel for Go)
func pageFromHTML(body []byte) map[string]any {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil
	}

	for n := range doc.Descendants() {
		if n.Type != html.ElementNode {
			continue
		}

		attr, ok := attrValue(n, "data-page")
		if !ok {
			continue
		}

		raw := attr
		if n.Data == "script" {
			raw = textContent(n)
		}

		if page := decodePage([]byte(raw)); page != nil {
			return page
		}
	}

	return nil
}

// decodePage decodes data as a page object, which must have a component.
func decodePage(data []byte) map[string]any {
	v, err := diff.Decode(data)
	if err != nil {
		return nil
	}

	page, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	if _, ok := page["component"].(string); !ok {
		return nil
	}
	return page
}

// comparablePage keeps the parts of a page object that describe what the
// user sees: the component and its props. Asset version, URL and Inertia
// bookkeeping keys differ between implementations without meaning anything.
func comparablePage(page map[string]any) map[string]any {
	return map[string]any{
		"component": page["component"],
		"props":     page["props"],
	}
}

func attrValue(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val, true
		}
	}
	return "", false
}

func textContent(n *html.Node) string {
	var b strings.Builder
	for c := range n.Descendants() {
		if c.Type == html.TextNode {
			b.WriteString(c.Data)
		}
	}
	return b.String()
}
