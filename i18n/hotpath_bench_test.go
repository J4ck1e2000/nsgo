package i18n

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/cldr"
)

func BenchmarkCatalogMatchHit(b *testing.B) {
	c := NewCatalog("en", "en-GB", "fr", "de", "ja", "zh-Hans", "zh-Hant", "es", "pt-BR", "ru", "ar")
	_ = c.Match("zh-TW")
	_ = c.Match("fr-CA")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.Match("zh-TW")
	}
}

func BenchmarkCatalogMatchOverlay(b *testing.B) {
	c := NewCatalog("en", "fr", "de", "ja")
	ov := &Overlay{extraLangs: []string{"es", "zh-Hant"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.MatchOverlay(ov, "zh-TW")
	}
}

func BenchmarkParentHit(b *testing.B) {
	_ = Parent("en-AU")
	_ = Parent("zh-TW")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = Parent("zh-TW")
	}
}

func BenchmarkTextsAt(b *testing.B) {
	var sb strings.Builder
	sb.WriteByte('\n')
	for i := range 200 {
		sb.WriteString("Message number ")
		sb.WriteString(strconv.Itoa(i))
		sb.WriteByte('\n')
	}
	t := NewTextLines(sb.String())
	_ = t.At(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = t.At(i % 200)
	}
}

func BenchmarkTextsIndexLines(b *testing.B) {
	var sb strings.Builder
	sb.WriteByte('\n')
	for i := range 500 {
		if i%25 == 0 {
			sb.WriteString(`"Line ` + strconv.Itoa(i) + `\nwith newline"`)
		} else {
			sb.WriteString("Localized menu label number " + strconv.Itoa(i))
		}
		sb.WriteByte('\n')
	}
	raw := sb.String()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := NewTextLines(raw)
		_ = t.At(42)
	}
}

func BenchmarkCardinalInt(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Cardinal("en-US", float64(i%100))
		_ = Cardinal("ru", float64(i%100))
		_ = Cardinal("ar", float64(i%100))
		_ = Cardinal("zh-CN", float64(i%100))
	}
}

func BenchmarkCardinalFloat(b *testing.B) {
	vals := []float64{0, 1, 1.0004, 1.5, 2.25, 21.0, 1000000.0, -3.75}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		v := vals[i%len(vals)]
		_ = Cardinal("en-US", v)
		_ = Cardinal("fr-FR", v)
		_ = Cardinal("pt-PT", v)
	}
}

func BenchmarkOrdinal(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Ordinal("en-US", float64(i%100))
	}
}

func BenchmarkFormatNumberSkeleton(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = FormatNumberSkeleton("en-US", 1234.567, ".00 group-off sign-except-zero")
	}
}

func BenchmarkOverlayFormat(b *testing.B) {
	cm, err := compileRuntimeMessage(
		"items",
		"{count, plural, =0 {No items for {name}} one {# item ({ratio, number, ::percent}) for {name}} other {# items ({ratio, number, ::.00}) for {name}}}",
		[]Param{
			{Name: "count", Kind: ParamInt},
			{Name: "name", Kind: ParamString},
			{Name: "ratio", Kind: ParamFloat},
		},
	)
	if err != nil {
		b.Fatal(err)
	}
	ov := &Overlay{
		entries: map[string]map[string]compiledMessage{
			"en": {"items": cm},
		},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ov.Format("en", "", "items", i%5, "Alice", 0.425)
	}
}

func BenchmarkFormatList(b *testing.B) {
	items20 := make([]string, 20)
	for i := range items20 {
		items20[i] = "item-" + strconv.Itoa(i)
	}
	b.Run("en_20", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = FormatList("en", items20, Conjunction, LongWidth)
		}
	})
	b.Run("es_5", func(b *testing.B) {
		items := []string{"uno", "dos", "tres", "cuatro", "historia"}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = FormatList("es", items, Conjunction, LongWidth)
		}
	})
	b.Run("he_5", func(b *testing.B) {
		items := []string{"א", "ב", "ג", "ד", "Alpha"}
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			_ = FormatList("he", items, Conjunction, LongWidth)
		}
	})
}

func BenchmarkFormatUnit(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = FormatUnit("en", 42.5, "kilometer-per-hour", ShortWidth)
	}
}

func BenchmarkFormatRelativeTime(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = FormatRelativeTime("en", -5, Minutes, RelativeOptions{Width: LongWidth, Named: true})
	}
}

func TestPluralOperandsParity(t *testing.T) {
	refOperands := func(n float64) pluralOperands {
		s := strconv.FormatFloat(math.Abs(n), 'f', 3, 64)
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
		whole, frac, _ := strings.Cut(s, ".")
		i, err := strconv.Atoi(whole)
		if err != nil {
			i = 1_000_000_000
		}
		f, _ := strconv.Atoi(frac)
		return pluralOperands{i: i, v: len(frac), f: f}
	}

	cases := []float64{
		0, -0.0, 1, -1, 2, 10, 11, 21, 100, 1000000,
		0.0001, 0.0004, 0.0005, 0.0006, 0.001, 0.0015, 0.0025, 0.005, 0.01, 0.1, 0.5, 0.9994, 0.9995, 0.9999,
		1.0004, 1.0005, 1.0006, 1.001, 1.25, 1.5, 1.9996, 2.5, 3.14159, 99.9999,
		123456.789, 1e12, 1e15, float64(1<<53 - 1), float64(1 << 53), 1e18, 9e18, 1e19, 1e20, 1e30, 1e300,
		-1.0004, -1.5, -1e20,
	}
	for _, n := range cases {
		got := operandsOf(n)
		want := refOperands(n)
		if got != want {
			t.Fatalf("operandsOf(%g): got %+v, want %+v", n, got, want)
		}
	}
}

func TestFormatListParity(t *testing.T) {
	langs := []string{"en", "de", "zh", "ja", "es", "he", "ar", "fr"}
	widths := []Width{LongWidth, ShortWidth, NarrowWidth}
	types := []ListType{Conjunction, Disjunction, UnitList}
	lists := [][]string{
		nil,
		{"only"},
		{"a", "b"},
		{"a", "b", "c"},
		{"uno", "dos", "tres", "hielo"},
		{"uno", "dos", "tres", "historia"},
		{"uno", "dos", "tres", "once"},
		{"uno", "dos", "tres", "11"},
		{"uno", "dos", "tres", "110"},
		{"א", "ב", "ג", "Alpha"},
		{"א", "ב", "ג", "ד"},
	}
	for _, lang := range langs {
		for _, typ := range types {
			for _, w := range widths {
				for _, items := range lists {
					got := FormatList(lang, items, typ, w)
					// Reference right-to-left evaluation.
					var want string
					switch len(items) {
					case 0:
						want = ""
					case 1:
						want = items[0]
					case 2:
						_, _, _, pair := cldr.ListPatterns(lang, typ, w)
						want = fillPattern(joint(lang, typ, pair, items[1]), items[0], items[1])
					default:
						start, middle, end, _ := cldr.ListPatterns(lang, typ, w)
						last := len(items) - 1
						s := fillPattern(joint(lang, typ, end, items[last]), items[last-1], items[last])
						for i := last - 2; i >= 1; i-- {
							s = fillPattern(middle, items[i], s)
						}
						want = fillPattern(start, items[0], s)
					}
					if got != want {
						t.Fatalf("FormatList(%q, %v, %v, %v): got %q, want %q", lang, items, typ, w, got, want)
					}
				}
			}
		}
	}
}
