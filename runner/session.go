package runner

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tungstengo/parity/diff"
	"github.com/tungstengo/parity/scenario"
)

// session is one side of a scenario run: a client with its own cookie jar,
// so each app keeps its own session and CSRF token.
type session struct {
	base   *url.URL
	csrf   scenario.CSRF
	jar    *cookiejar.Jar
	client *http.Client

	// inertiaVersion is the asset version from the last page object seen,
	// sent back on Inertia requests as the Inertia client does.
	inertiaVersion string
}

// Body kinds, as reported when the two sides answer with different kinds.
const (
	kindPage    = "Inertia page"
	kindJSON    = "JSON"
	kindBadJSON = "JSON that does not parse"
	kindHTML    = "HTML"
	kindText    = "text"
	kindFile    = "a file"
	kindNone    = "no body"
)

// response holds the parts of an HTTP response that are compared.
type response struct {
	status   int
	location string
	header   http.Header

	// noToken marks a form sent without a CSRF token: no answer before it
	// had set the cookie the token is in.
	noToken bool

	kind string
	raw  []byte         // the body as received
	json any            // decoded body, when kind is kindJSON
	page map[string]any // Inertia page object, when kind is kindPage
}

// maxBody caps how much of a response body is read. A larger answer is an
// error rather than cut short: two answers that only differ past the cap
// would otherwise compare equal.
const maxBody = 10 << 20

func newSession(side scenario.Side, csrf scenario.CSRF) (*session, error) {
	base, err := url.Parse(side.URL)
	if err != nil {
		return nil, err
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}

	return &session{
		base: base,
		csrf: csrf,
		jar:  jar,
		client: &http.Client{
			Jar:     jar,
			Timeout: 30 * time.Second,
			// Redirects are not followed, so the redirect itself is compared...
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (s *session) do(ctx context.Context, step scenario.Step) (response, error) {
	target, err := s.resolve(step.Path())
	if err != nil {
		return response{}, err
	}

	resp, err := s.send(ctx, step.Method(), target, step.Form, step.Inertia)
	if err != nil {
		return response{}, err
	}

	// An Inertia request with a stale or missing asset version gets 409 from
	// Laravel PHP, and the browser then loads the page in full. Do the same...
	if step.Inertia && step.Method() == http.MethodGet && resp.status == http.StatusConflict {
		return s.send(ctx, http.MethodGet, target, nil, false)
	}

	return resp, nil
}

func (s *session) send(ctx context.Context, method string, target *url.URL, form map[string]string, inertia bool) (response, error) {
	var body io.Reader
	if method == http.MethodPost {
		values := url.Values{}
		for k, v := range form {
			values.Set(k, v)
		}
		body = strings.NewReader(values.Encode())
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return response{}, err
	}

	// Look like a browser submitting a page, so Laravel answers with redirects
	// and HTML rather than JSON...
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	if inertia {
		req.Header.Set("X-Inertia", "true")
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		if s.inertiaVersion != "" {
			req.Header.Set("X-Inertia-Version", s.inertiaVersion)
		}
	}

	token := ""
	if method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if token = s.csrfToken(target); token != "" {
			req.Header.Set(s.csrf.Header, token)
		}
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return response{}, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return response{}, fmt.Errorf("reading body: %w", err)
	}
	if len(data) > maxBody {
		return response{}, fmt.Errorf("%s %s answered more than %d MiB, more than parity compares", req.Method, target, maxBody>>20)
	}

	out := response{
		status:   resp.StatusCode,
		location: s.normalizeLocation(target, resp.Header.Get("Location")),
		header:   resp.Header,
		noToken:  method == http.MethodPost && token == "",
		raw:      data,
	}
	s.readBody(&out, resp.Header, data)

	return out, nil
}

// readBody classifies the body and decodes the parts that are compared.
func (s *session) readBody(out *response, h http.Header, data []byte) {
	mediaType, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	out.kind = kindOf(mediaType, data)

	if h.Get("X-Inertia") == "true" || mediaType == "text/html" {
		page := decodePage(data)
		if page == nil && mediaType == "text/html" {
			page = pageFromHTML(data)
		}
		if page != nil {
			out.kind, out.page = kindPage, page
			s.inertiaVersion = versionOf(page)
			return
		}
	}

	if out.kind == kindBadJSON {
		if v, err := diff.Decode(data); err == nil {
			out.kind, out.json = kindJSON, v
		}
	}
}

// kindOf tells bodies apart by their type and, where that says little, by
// what is in them. JSON counts as bad until it is parsed.
func kindOf(mediaType string, data []byte) string {
	switch {
	case len(bytes.TrimSpace(data)) == 0:
		return kindNone
	case mediaType == "application/json" || strings.HasSuffix(mediaType, "+json"):
		return kindBadJSON
	case mediaType == "text/html" || mediaType == "application/xhtml+xml":
		return kindHTML
	case mediaType != "application/pdf" && utf8.Valid(data) && !bytes.ContainsRune(data, 0):
		return kindText
	}
	return kindFile
}

func versionOf(page map[string]any) string {
	switch v := page["version"].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func (s *session) resolve(path string) (*url.URL, error) {
	ref, err := url.Parse(path)
	if err != nil {
		return nil, fmt.Errorf("bad path %q: %w", path, err)
	}
	if ref.IsAbs() {
		return nil, fmt.Errorf("path %q must be relative to the app URL", path)
	}

	u := *s.base
	u.Path = strings.TrimRight(s.base.Path, "/") + "/" + strings.TrimLeft(ref.Path, "/")
	// As the scenario writes it: %2F is not a slash.
	u.RawPath = strings.TrimRight(s.base.EscapedPath(), "/") + "/" + strings.TrimLeft(ref.EscapedPath(), "/")
	u.RawQuery = ref.RawQuery
	return &u, nil
}

// csrfToken returns the token from the CSRF cookie, decoded the way Axios and
// the Inertia client decode it before sending it back.
func (s *session) csrfToken(target *url.URL) string {
	for _, c := range s.jar.Cookies(target) {
		if c.Name != s.csrf.Cookie {
			continue
		}
		if v, err := url.PathUnescape(c.Value); err == nil {
			return v
		}
		return c.Value
	}
	return ""
}

// normalizeLocation makes a Location header comparable across the two apps:
// a redirect to the app's own host becomes a path, and query parameters are
// sorted. One that moves between http and https keeps saying so, and a
// fragment stays. Redirects to other hosts are kept whole.
func (s *session) normalizeLocation(request *url.URL, location string) string {
	if location == "" {
		return ""
	}

	ref, err := url.Parse(location)
	if err != nil {
		return location
	}
	u := request.ResolveReference(ref)

	query := u.Query().Encode()
	if u.Host != s.base.Host {
		u.RawQuery = query
		return u.String()
	}

	out := u.EscapedPath()
	if out == "" {
		out = "/"
	}
	if query != "" {
		out += "?" + query
	}
	if u.Fragment != "" {
		out += "#" + u.EscapedFragment()
	}
	if u.Scheme != s.base.Scheme {
		out = u.Scheme + "://(this app)" + out
	}
	return out
}
