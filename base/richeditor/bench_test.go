package richeditor

import (
	"fmt"
	"strings"
	"testing"
)

func buildRichBenchMarkdown(sections int) string {
	var sb strings.Builder
	for i := range sections {
		fmt.Fprintf(&sb, "## Section %d: Architecture & Performance\n\n", i+1)
		fmt.Fprintf(&sb, "This is paragraph %d with **bold text**, *italic emphasis*, ~~strikethrough~~, `inline_code_%d`, and a [reference link](https://example.com/docs/%d \"Doc %d\"). It includes normal prose with punctuation, numbers 12345, and multiple sentences for realistic parsing and serialization.\n\n", i+1, i, i, i)
		fmt.Fprintf(&sb, "> Quoted note %d with *nested emphasis* and `code` inside a blockquote.\n\n", i+1)
		fmt.Fprintf(&sb, "- Bullet item %d alpha with **strong** text\n- Bullet item %d beta with `snippet`\n- Bullet item %d gamma\n\n", i+1, i+1, i+1)
		fmt.Fprintf(&sb, "- [x] Completed task %d\n- [ ] Pending task %d\n\n", i+1, i+1)
		fmt.Fprintf(&sb, "```go\nfunc step%d(n int) int {\n\treturn n*2 + 1\n}\n```\n\n", i+1)
		if i%5 == 0 {
			fmt.Fprintf(&sb, "| Metric | Before | After |\n| --- | --- | --- |\n| Latency %d | 120ms | 18ms |\n| Allocs %d | 4500 | 120 |\n\n", i+1, i+1)
		}
	}
	return sb.String()
}

func benchRichSchema(b *testing.B) *Schema {
	b.Helper()
	exts := append(StarterKit(StarterOptions{}), TableKit(TableOptions{}))
	s, err := NewSession(SessionConfig{Extensions: exts})
	if err != nil {
		b.Fatal(err)
	}
	return s.State().Schema
}

func BenchmarkMarkdownRoundTrip(b *testing.B) {
	schema := benchRichSchema(b)
	md := buildRichBenchMarkdown(40)
	doc, err := ParseMarkdown(schema, md)
	if err != nil {
		b.Fatal(err)
	}

	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			got, err := ParseMarkdown(schema, md)
			if err != nil || got == nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Write", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			out := WriteMarkdown(doc)
			if len(out) == 0 {
				b.Fatal("empty markdown")
			}
		}
	})
}

func BenchmarkHTMLRoundTrip(b *testing.B) {
	schema := benchRichSchema(b)
	md := buildRichBenchMarkdown(40)
	doc, err := ParseMarkdown(schema, md)
	if err != nil {
		b.Fatal(err)
	}
	htmlStr := WriteHTML(doc)

	b.Run("Write", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			out := WriteHTML(doc)
			if len(out) == 0 {
				b.Fatal("empty html")
			}
		}
	})
	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			got, err := ParseHTML(schema, htmlStr)
			if err != nil || got == nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkJSONRoundTrip(b *testing.B) {
	schema := benchRichSchema(b)
	md := buildRichBenchMarkdown(40)
	doc, err := ParseMarkdown(schema, md)
	if err != nil {
		b.Fatal(err)
	}
	jsonStr := DocJSONString(doc)

	b.Run("Serialize", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			out := DocJSONString(doc)
			if len(out) == 0 {
				b.Fatal("empty json")
			}
		}
	})
	b.Run("Parse", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			got, err := DocFromJSONString(schema, jsonStr)
			if err != nil || got == nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkDocumentOps1000Paragraphs(b *testing.B) {
	schema := benchRichSchema(b)
	md := makeLargeMarkdown(1000)
	doc, err := ParseMarkdown(schema, md)
	if err != nil {
		b.Fatal(err)
	}
	midPos := paragraphStartPos(doc, 500) + 10
	endPos := paragraphStartPos(doc, 999) + 10
	bold := schema.Mark("bold", nil)

	b.Run("Resolve/Middle", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = doc.Resolve(midPos)
		}
	})
	b.Run("Resolve/End", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			_ = doc.Resolve(endPos)
		}
	})
	b.Run("InsertChar/Middle", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			tr := NewTransform(doc).Insert(midPos, schema.Text("a"))
			if tr.Err != nil {
				b.Fatal(tr.Err)
			}
		}
	})
	b.Run("AddMark/10Paragraphs", func(b *testing.B) {
		from := paragraphStartPos(doc, 500)
		to := paragraphStartPos(doc, 510) + 20
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			tr := NewTransform(doc).AddMark(from, to, bold)
			if tr.Err != nil {
				b.Fatal(tr.Err)
			}
		}
	})
	b.Run("FindDiffStart/End", func(b *testing.B) {
		edited := NewTransform(doc).Insert(endPos, schema.Text("z")).Doc
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			if diff := findDiffStart(doc.Content, edited.Content, 0); diff < 0 {
				b.Fatal("expected diff")
			}
		}
	})
}

func BenchmarkSearch1000Paragraphs(b *testing.B) {
	md := makeLargeMarkdown(1000)
	exts := append(StarterKit(StarterOptions{}), Search(SearchOptions{MatchClass: "match"}))
	s, err := NewSession(SessionConfig{Extensions: exts, Markdown: md})
	if err != nil {
		b.Fatal(err)
	}
	q := SearchQuery{Text: "sample"}
	s.Dispatch(SetSearchState(s.State().Tr(), q, nil))
	st0 := s.State()
	midPos := paragraphStartPos(st0.Doc, 500) + 10

	b.Run("FullScan", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			tr := SetSearchState(st0.Tr(), q, nil)
			next, _ := st0.Apply(tr)
			if len(SearchStateOf(next).Matches) != 1000 {
				b.Fatalf("matches = %d", len(SearchStateOf(next).Matches))
			}
		}
	})
	b.Run("IncrementalEdit", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			tr := st0.Tr()
			tr.Insert(midPos, st0.Schema.Text("x"))
			next, _ := st0.Apply(tr)
			if len(SearchStateOf(next).Matches) != 1000 {
				b.Fatalf("matches = %d", len(SearchStateOf(next).Matches))
			}
		}
	})
}
