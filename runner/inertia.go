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
// user sees: the component, its props, the messages flashed onto it and
// which props the page loads after it shows. Asset version, URL and Inertia's
// other bookkeeping differ between implementations without meaning anything.
func comparablePage(page map[string]any) map[string]any {
	return map[string]any{
		"component":     page["component"],
		"props":         page["props"],
		"flash":         orEmpty(page["flash"]),
		"deferredProps": deferred(page["deferredProps"]),
	}
}

// orEmpty makes no value, and PHP's empty array, an empty object, so a page
// that leaves the key out equals one that has nothing in it.
func orEmpty(v any) any {
	if list, ok := v.([]any); v == nil || ok && len(list) == 0 {
		return map[string]any{}
	}
	return v
}

// deferred names the deferred props of a page, {"group": ["prop"]}. The
// group only says which of them share a request.
func deferred(v any) map[string]any {
	out := map[string]any{}
	groups, _ := v.(map[string]any)
	for _, names := range groups {
		list, _ := names.([]any)
		for _, name := range list {
			if s, ok := name.(string); ok {
				out[s] = true
			}
		}
	}
	return out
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
