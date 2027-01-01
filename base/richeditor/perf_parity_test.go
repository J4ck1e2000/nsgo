package richeditor

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestDocJSONStringMatchesMarshalNodeJSON(t *testing.T) {
	exts := append(StarterKit(StarterOptions{}), TableKit(TableOptions{}))
	s, err := NewSession(SessionConfig{Extensions: exts})
	if err != nil {
		t.Fatal(err)
	}
	schema := s.State().Schema
	md := buildRichBenchMarkdown(4)
	doc, err := ParseMarkdown(schema, md)
	if err != nil {
		t.Fatal(err)
	}
	// Add tricky escaping cases: HTML chars, control chars, line/para separators, float/array attrs.
	tricky := schema.Node("paragraph", nil,
		schema.Text("a<b&c>d\"e\\f\t\n\r\x00\x1f\u2028\u2029",
			schema.Mark("bold", nil),
			schema.Mark("link", Attrs{"href": "https://example.com/?a=1&b=<2>", "title": "t\"q"}),
		),
	)
	tbl := schema.Node("table", nil,
		schema.Node("tableRow", nil,
			schema.Node("tableHeader", Attrs{"colspan": 2, "rowspan": 1, "colwidth": []float64{120.5, 80}}, schema.Node("paragraph", nil, schema.Text("H"))),
		),
	)
	doc = doc.Copy(doc.Content.AddToEnd(tricky).AddToEnd(tbl))

	got := DocJSONString(doc)
	wantBytes, err := json.Marshal(NodeJSON(doc))
	if err != nil {
		t.Fatal(err)
	}
	if got != string(wantBytes) {
		t.Fatalf("DocJSONString mismatch:\ngot:  %s\nwant: %s", got, string(wantBytes))
	}

	// Invalid UTF-8 produces valid JSON that decodes identically to json.Marshal.
	badUTF8 := schema.Node("doc", nil, schema.Node("paragraph", nil, schema.Text("x\xffy")))
	gotBad := DocJSONString(badUTF8)
	back, err := DocFromJSONString(schema, gotBad)
	if err != nil || back.TextContent() != "x\ufffdy" {
		t.Fatalf("invalid UTF-8 round-trip: err=%v text=%q json=%s", err, back.TextContent(), gotBad)
	}
}

func TestFragmentBlockOffsetsParity(t *testing.T) {
	s := kitSession(t, SessionConfig{Markdown: makeLargeMarkdown(100)})
	doc := s.State().Doc
	if len(doc.Content.blockOffsets) == 0 {
		t.Fatal("expected blockOffsets to be built for 100 paragraphs")
	}
	plain := &Fragment{Content: doc.Content.Content, Size: doc.Content.Size}
	for pos := 0; pos <= doc.Content.Size; pos++ {
		for _, round := range []bool{false, true} {
			gi, goff := doc.Content.findIndex(pos, round)
			wi, woff := plain.findIndex(pos, round)
			if gi != wi || goff != woff {
				t.Fatalf("findIndex(%d, %v) = (%d,%d), want (%d,%d)", pos, round, gi, goff, wi, woff)
			}
		}
	}
	// ReplaceChild with delta == 0 shares blockOffsets, delta != 0 shifts cleanly.
	p32 := doc.Child(32)
	sameSize := p32.Copy(FragmentFrom(s.State().Schema.Text(strings.Repeat("x", p32.Content.Size))))
	fSame := doc.Content.ReplaceChild(32, sameSize)
	if &fSame.blockOffsets[0] != &doc.Content.blockOffsets[0] {
		t.Fatal("expected delta==0 ReplaceChild to share blockOffsets")
	}
	bigger := p32.Copy(FragmentFrom(s.State().Schema.Text(strings.Repeat("y", p32.Content.Size+7))))
	fBig := doc.Content.ReplaceChild(32, bigger)
	plainBig := &Fragment{Content: fBig.Content, Size: fBig.Size}
	for pos := 0; pos <= fBig.Size; pos += 17 {
		gi, goff := fBig.findIndex(pos, false)
		wi, woff := plainBig.findIndex(pos, false)
		if gi != wi || goff != woff {
			t.Fatalf("after ReplaceChild findIndex(%d) = (%d,%d), want (%d,%d)", pos, gi, goff, wi, woff)
		}
	}
}

func TestUTF16DiffOffsetParity(t *testing.T) {
	ref := func(a, b string) int {
		ra, rb := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
		j := 0
		for j < len(ra) && j < len(rb) && ra[j] == rb[j] {
			j++
		}
		return j
	}
	pairs := [][2]string{
		{"", "a"},
		{"abc", "abd"},
		{"abc", "abcdef"},
		{"hello 😀 world", "hello 😁 world"}, // shared high surrogate 0xD83D!
		{"🚲 a", "🚲 b"},
		{"中文测试", "中文替换"},
		{"same😀prefix", "same😀prefix!"},
	}
	for _, p := range pairs {
		if got, want := utf16DiffOffset(p[0], p[1]), ref(p[0], p[1]); got != want {
			t.Fatalf("utf16DiffOffset(%q, %q) = %d, want %d", p[0], p[1], got, want)
		}
		if got, want := utf16DiffOffset(p[1], p[0]), ref(p[1], p[0]); got != want {
			t.Fatalf("utf16DiffOffset(%q, %q) = %d, want %d", p[1], p[0], got, want)
		}
	}
}

func TestCollapseHTMLWhitespaceParity(t *testing.T) {
	ref := func(s string) string {
		text := strings.Join(strings.Fields(s), " ")
		if strings.TrimSpace(s) != "" {
			if len(s) > 0 && (s[0] == ' ' || s[0] == '\n') {
				text = " " + text
			}
			if last := s[len(s)-1]; last == ' ' || last == '\n' {
				text += " "
			}
		}
		return text
	}
	cases := []string{
		"",
		" ",
		"   \t\n  ",
		"hello",
		"hello world",
		" hello world ",
		"\nhello\t\tworld\n",
		"  hello   world  ",
		"\thello\t",
		"a\u00a0b",
		" \u00a0hello\u2003world ",
		"café  naïve",
		"a\r\nb",
	}
	for _, tc := range cases {
		if got, want := collapseHTMLWhitespace(tc), ref(tc); got != want {
			t.Fatalf("collapseHTMLWhitespace(%q) = %q, want %q", tc, got, want)
		}
	}
}

func TestSearchLiteralUnicodeCaseFoldingParity(t *testing.T) {
	// Ensure Kelvin sign (U+212A) and long s (U+017F) still match case-insensitive
	// ASCII queries via fallback to regexp when the run contains non-ASCII.
	exts := append(StarterKit(StarterOptions{}), Search(SearchOptions{MatchClass: "m"}))
	s, err := NewSession(SessionConfig{
		Extensions: exts,
		Markdown:   "Sample text with Kelvin and ſample and SAMPLE.\n",
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Dispatch(SetSearchState(s.State().Tr(), SearchQuery{Text: "sample"}, nil))
	if got := len(SearchStateOf(s.State()).Matches); got != 3 {
		t.Fatalf("case-insensitive matches for sample = %d, want 3", got)
	}
	s.Dispatch(SetSearchState(s.State().Tr(), SearchQuery{Text: "kelvin"}, nil))
	if got := len(SearchStateOf(s.State()).Matches); got != 1 {
		t.Fatalf("case-insensitive matches for kelvin = %d, want 1", got)
	}
}
