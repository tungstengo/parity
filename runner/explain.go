package runner

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// answerOf keeps what parity explain shows of a response: an Inertia page or
// a JSON body indented, anything else as received, cut at maxExplainBody.
func answerOf(r response) Answer {
	a := Answer{Status: r.status, Location: r.location, Header: r.header, Kind: r.kind}

	var v any
	switch r.kind {
	case kindPage:
		v = r.page
	case kindJSON:
		v = r.json
	}
	if v != nil {
		if out, err := json.MarshalIndent(v, "", "  "); err == nil {
			a.Body = cut(string(out))
			return a
		}
	}
	a.Body = cut(string(r.raw))
	return a
}

func cut(s string) string {
	if len(s) <= maxExplainBody {
		return s
	}
	end := maxExplainBody
	for end > 0 && !utf8.RuneStart(s[end]) {
		end-- // do not split a character
	}
	return s[:end] + fmt.Sprintf("\n… %d more bytes", len(s)-end)
}
