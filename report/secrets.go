package report

import "regexp"

// Parts of the names of fields, props and columns whose values do not belong
// in an issue or an AI agent's chat. A number is hidden only where one is a
// secret: tokens_used: 512 is not.
const (
	numberSecret = `(?:password|passwd|card_?-?n|cvc|cvv|\botp\b|_otp\b|\botp_)`
	textSecret   = `(?:` + numberSecret + `|passphrase|secret|token|api_?-?key|private_?-?key|credential|iban)`
)

// The values as parity prints them: a text, also one whose end was cut off
// or that is inside another text, and a number.
const (
	shownText   = `(?:\.\.\.)?"(?:[^"\\\n]|\\.)*"?|\\"[^"\\\n]*(?:\\")?`
	shownNumber = `-?\d[\d.]*`
)

var (
	secretText   = secretPattern(textSecret, shownText)
	secretNumber = secretPattern(numberSecret, shownNumber)

	// secretQuery is a secret in an address: ?token=x.
	secretQuery = regexp.MustCompile(`(?i)([?&][^=&"\s]*` + textSecret + `[^=&"\s]*=)[^&"\s#]+`)

	// secretField is one in a page: <input name="_token" value="x">.
	secretField = regexp.MustCompile(`(?i)((?:name|id)="[^"]*` + textSecret + `[^"]*"[^>]*?(?:value|content)=")[^"]+`)
)

// secretPattern finds a name, one or two values after it, and what stands
// between them: "token": "x", token="x", $.token: old "x", new "y" and
// token: from "x" to "y".
func secretPattern(name, value string) *regexp.Regexp {
	const around = `[\w$.\[\]"\\-]*`
	return regexp.MustCompile(`(?i)(` + around + name + around + `(?::\s?|=)(?:old |from |missing in new \(old |only in new \()?)(` +
		value + `)(?:(, new | to )(` + value + `))?`)
}

// maskSecrets writes *** for the values of secrets in s.
func maskSecrets(s string) string {
	for _, pattern := range []*regexp.Regexp{secretText, secretNumber} {
		s = pattern.ReplaceAllStringFunc(s, func(match string) string {
			m := pattern.FindStringSubmatch(match)
			out := m[1] + stars(m[2])
			if m[3] != "" {
				out += m[3] + stars(m[4])
			}
			return out
		})
	}
	s = secretQuery.ReplaceAllString(s, "${1}***")
	return secretField.ReplaceAllString(s, "${1}***")
}

// stars hides a value; an empty text hides nothing.
func stars(value string) string {
	switch {
	case value == `""` || value == `\"\"`:
		return value
	case value[0] == '\\':
		return `\"***\"`
	}
	return `"***"`
}
