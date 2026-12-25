package diff

import (
	"strings"
	"testing"
)

func mustDecode(t *testing.T, s string) any {
	t.Helper()
	v, err := Decode([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestJSON(t *testing.T) {
	tests := []struct {
		name   string
		old    string
		new    string
		ignore []string
		want   []string
	}{
		{"equal", `{"a":1,"b":[1,2]}`, `{"b":[1,2],"a":1}`, nil, nil},
		{"number forms", `{"n":1}`, `{"n":1.0}`, nil, nil},
		{"changed value", `{"post":{"title":"Merhaba"}}`, `{"post":{"title":"Selam"}}`, nil,
			[]string{`$.post.title: old "Merhaba", new "Selam"`}},
		{"missing and extra keys", `{"a":1,"b":2}`, `{"b":2,"c":3}`, nil,
			[]string{`$.a: missing in new (old 1)`, `$.c: only in new (3)`}},
		{"type change", `{"a":"1"}`, `{"a":1}`, nil, []string{`$.a: old "1", new 1`}},
		{"null", `{"a":null}`, `{"a":{}}`, nil, []string{`$.a: old null, new object with 0 keys`}},
		{"array order matters", `[1,2]`, `[2,1]`, nil, []string{`$: same items in a different order (new order, by old position: 1, 0)`}},
		{"reordered objects, ignored ids", `{"data":[{"id":1,"t":"a"},{"id":2,"t":"b"},{"id":3,"t":"c"}]}`,
			`{"data":[{"id":9,"t":"c"},{"id":8,"t":"a"},{"id":7,"t":"b"}]}`, []string{"$..id"},
			[]string{`$.data: same items in a different order (new order, by old position: 2, 0, 1)`}},
		{"reordered duplicates", `["x","x","y"]`, `["y","x","x"]`, nil,
			[]string{`$: same items in a different order (new order, by old position: 2, 0, 1)`}},
		{"not a reordering", `[1,2,3]`, `[2,1,4]`, nil,
			[]string{`$[0]: old 1, new 2`, `$[1]: old 2, new 1`, `$[2]: old 3, new 4`}},
		{"array length", `{"xs":[1,2,3]}`, `{"xs":[1,2]}`, nil,
			[]string{`$.xs: old 3 items, new 2 items`, `$.xs[2]: missing in new (old 3)`}},
		{"one item put in front", `[{"id":2,"t":"b"},{"id":3,"t":"c"}]`, `[{"id":1,"t":"a"},{"id":2,"t":"b"},{"id":3,"t":"c"}]`, nil,
			[]string{`$: old 2 items, new 3 items`, `$[0]: only in new ({"id":1,"t":"a"})`}},
		{"one gone, one changed", `[1,2,3,4]`, `[1,3,5]`, nil,
			[]string{`$: old 4 items, new 3 items`, `$[1]: missing in new (old 2)`, `$[3]: old 4, new 5`}},
		{"a page that moved on by one", `["a","b","c","d"]`, `["b","c","d","e"]`, nil,
			[]string{`$[0]: missing in new (old "a")`, `$[3]: only in new ("e")`}},
		{"a value changed in place", `["x","x","y"]`, `["x","y","y"]`, nil, []string{`$[1]: old "x", new "y"`}},
		{"an extra item that is ignored", `{"xs":[1]}`, `{"xs":[1,2]}`, []string{"$.xs[*]"}, []string{`$.xs: old 1 items, new 2 items`}},
		{"odd key", `{"a b":1}`, `{"a b":2}`, nil, []string{`$["a b"]: old 1, new 2`}},
		{"ignore recursive", `{"id":1,"posts":[{"id":5,"t":"x"}]}`, `{"id":2,"posts":[{"id":9,"t":"x"}]}`,
			[]string{"$..id"}, nil},
		{"ignore exact", `{"props":{"head":["a"],"name":"x"}}`, `{"props":{"name":"x"}}`,
			[]string{"$.props.head"}, nil},
		{"ignore wildcard index", `{"xs":[{"at":1,"v":1},{"at":2,"v":2}]}`, `{"xs":[{"at":3,"v":1},{"at":4,"v":9}]}`,
			[]string{"$.xs[*].at"}, []string{`$.xs[1].v: old 2, new 9`}},
		{"ignore one index", `{"xs":[1,2]}`, `{"xs":[5,2]}`, []string{"$.xs[0]"}, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ignore, err := ParsePaths(tt.ignore)
			if err != nil {
				t.Fatal(err)
			}

			got := JSON(mustDecode(t, tt.old), mustDecode(t, tt.new), ignore)

			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tt.want, "\n"))
			}
		})
	}
}

func TestParsePathErrors(t *testing.T) {
	for _, raw := range []string{"id", "$.", "$.a[0", "$..", "$a"} {
		if _, err := ParsePath(raw); err == nil {
			t.Errorf("ParsePath(%q) succeeded, want error", raw)
		}
	}
}

func TestDescribeShortensLongStrings(t *testing.T) {
	got := describe(strings.Repeat("ş", 200))
	if r := []rune(got); len(r) != 80 || !strings.HasSuffix(got, "...") {
		t.Fatalf("got %d runes: %q", len(r), got)
	}
}

// Two long texts that differ at their end showed the same 80 characters on
// both sides.
func TestLongTextsShowWhereTheyDiffer(t *testing.T) {
	same := strings.Repeat("aynı metin ", 30)
	got := JSON(same+"bir", same+"iki", nil)
	want := `$: old ..."nı metin aynı metin bir", new ..."nı metin aynı metin iki"`
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestDecodeRefusesWhatFollows(t *testing.T) {
	for _, s := range []string{`{"a":1}{"b"`, `{"a":1} x`, `[1]]`, ``} {
		if v, err := Decode([]byte(s)); err == nil {
			t.Errorf("Decode(%q) = %v, want an error", s, v)
		}
	}
	if _, err := Decode([]byte("{\"a\":1}\n\n")); err != nil {
		t.Errorf("a line end after the document: %v", err)
	}
}

func TestText(t *testing.T) {
	for _, c := range []struct {
		name, old, new string
		want           []string
	}{
		{"same", "id,name\n1,Ada\n", "id,name\n1,Ada\n", nil},
		{"a changed line", "id,name\n1,Ada\n2,Can\n", "id,name\n1,Ada\n2,Cem\n", []string{`line 3: old "2,Can", new "2,Cem"`}},
		{"a line put in", "id\n2\n3", "id\n1\n2\n3", []string{`line 2: only in new ("1")`}},
		{"a line gone", "id\n1\n2", "id\n2", []string{`line 2: missing in new (old "1")`}},
		{"line ends", "a\r\nb", "a\nb", []string{`line 1: old "a\r", new "a"`}},
	} {
		if got := Text(c.old, c.new); strings.Join(got, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
