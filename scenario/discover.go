package scenario

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Route is one entry of `php artisan route:list --json`.
type Route struct {
	Domain     *string  `json:"domain"`
	Method     string   `json:"method"`
	URI        string   `json:"uri"`
	Name       *string  `json:"name"`
	Middleware []string `json:"middleware"`
}

// toolPrefixes are routes that belong to development and monitoring tools,
// not to the app being ported.
var toolPrefixes = []string{"telescope", "horizon", "pulse", "livewire", "sanctum/csrf-cookie", "log-viewer", "docs/api"}

// ParseRoutes reads the JSON `php artisan route:list --json` prints.
func ParseRoutes(data []byte) ([]Route, error) {
	var routes []Route
	if err := json.Unmarshal(data, &routes); err != nil {
		return nil, fmt.Errorf("reading route:list JSON: %w", err)
	}
	return routes, nil
}

// SmokeRoutes keeps the routes a smoke test can call as they are: GET, no
// {parameters}, no domain of their own, not a tool's (Telescope, a
// "_ignition"-style internal). They come back sorted by URI, each once.
func SmokeRoutes(routes []Route) []Route {
	var out []Route
	seen := map[string]bool{}
	for _, r := range routes {
		uri := "/" + strings.Trim(r.URI, "/")
		switch {
		case !slices.Contains(strings.Split(r.Method, "|"), "GET"),
			strings.Contains(uri, "{"),
			r.Domain != nil && *r.Domain != "",
			strings.HasPrefix(uri, "/_"),
			isTool(uri),
			seen[uri]:
			continue
		}
		seen[uri] = true
		r.URI = uri
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].URI < out[j].URI })
	return out
}

func isTool(uri string) bool {
	for _, p := range toolPrefixes {
		if uri == "/"+p || strings.HasPrefix(uri, "/"+p+"/") {
			return true
		}
	}
	return false
}

// SmokeScenario writes routes as one scenario: a GET per route, the routes
// behind auth marked, since without a login step both apps should simply
// redirect them to the login page.
func SmokeScenario(name string, routes []Route) string {
	var b strings.Builder
	b.WriteString("# Written by `parity discover`: one GET per route without parameters.\n")
	b.WriteString("# Routes marked \"needs login\" are compared logged out; add a login\n")
	b.WriteString("# step at the top (see the README) to compare them logged in.\n")
	fmt.Fprintf(&b, "name: %s\nsteps:\n", quoteYAML(name))
	for _, r := range routes {
		fmt.Fprintf(&b, "  - get: %s", quoteYAML(r.URI))
		var notes []string
		if r.Name != nil && *r.Name != "" {
			notes = append(notes, *r.Name)
		}
		if slices.ContainsFunc(r.Middleware, func(m string) bool { return m == "auth" || strings.HasPrefix(m, "auth:") }) {
			notes = append(notes, "needs login")
		}
		if len(notes) > 0 {
			fmt.Fprintf(&b, "    # %s", strings.Join(notes, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// quoteYAML writes s as a double-quoted YAML string, which JSON escaping
// produces exactly.
func quoteYAML(s string) string {
	out, _ := json.Marshal(s)
	return string(out)
}
