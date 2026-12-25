package report

import "testing"

// What parity explain writes is made to be pasted elsewhere.
func TestMaskSecrets(t *testing.T) {
	for in, want := range map[string]string{
		`"token": "abc",`:                                        `"token": "***",`,
		`"api_key": "a\"b", "name": "Ada"`:                       `"api_key": "***", "name": "Ada"`,
		`"card_number": 4242424242424242,`:                       `"card_number": "***",`,
		`json $.user.remember_token: old "a", new "b"`:           `json $.user.remember_token: old "***", new "***"`,
		`json $["api-key"]: old "a", new null`:                   `json $["api-key"]: old "***", new null`,
		`json $.token: missing in new (old "a")`:                 `json $.token: missing in new (old "***")`,
		`json $.token: only in new ("a")`:                        `json $.token: only in new ("***")`,
		`json $.token: old ..."abc", new ..."abd"`:               `json $.token: old "***", new "***"`,
		`+ users {email: "a@b.c", password: "$2y$12$x"}`:         `+ users {email: "a@b.c", password: "***"}`,
		`db users: row {id: "1"} client_secret: from "a" to "b"`: `db users: row {id: "1"} client_secret: from "***" to "***"`,
		`{password: null, token: ""}`:                            `{password: null, token: ""}`,
		`"footprint": "12", "title": "My token: none"`:           `"footprint": "12", "title": "My token: none"`,
		`{"id":1,"token":"abc","n":2}`:                           `{"id":1,"token":"***","n":2}`,
		`meta: "{\"token\":\"abc\",\"n\":1}"`:                    `meta: "{\"token\":\"***\",\"n\":1}"`,
		`json $.tokens[0].value: old "a", new "b"`:               `json $.tokens[0].value: old "***", new "***"`,
		`json $.tokens: old 3 items, new 2 items`:                `json $.tokens: old 3 items, new 2 items`,
		`"tokens_used": 512, "cvc": 123`:                         `"tokens_used": 512, "cvc": "***"`,
		"\"token\": \"abc\n… 90 more bytes":                      "\"token\": \"***\"\n… 90 more bytes",
		`name="Ada" password="x y"`:                              `name="Ada" password="***"`,
		`location: old "/reset?email=a%40b.c&token=abc"`:         `location: old "/reset?email=a%40b.c&token=***"`,
		`<input type="hidden" name="_token" value="abc">`:        `<input type="hidden" name="_token" value="***">`,
		`<input name="token"><input name="q" value="shown">`:     `<input name="token"><input name="q" value="shown">`,
	} {
		if got := maskSecrets(in); got != want {
			t.Errorf("maskSecrets(%s)\n got %s\nwant %s", in, got, want)
		}
	}
}
