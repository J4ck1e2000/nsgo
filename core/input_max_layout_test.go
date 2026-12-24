package core_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A leaf's contribution to its parent is clamped by its min and max sizes,
// as a view with children is, so the parent does not keep the uncut content
// size.
func TestLeafMaxSizesClampParent(t *testing.T) {
	longLines := strings.Repeat("line\n", 60)

	t.Run("multiline input max height", func(t *testing.T) {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				core.View{TestID: "parent", Children: []core.Node{
					core.Input{TestID: "field", Multiline: true, Value: func() string { return longLines },
						Style: core.Style{Width: core.Pt(200), MaxHeight: core.Pt(120)}},
				}},
			}}
		})
		parent, field := app.Find("id:parent").WindowFrame().Size, app.Find("id:field").WindowFrame().Size
		if field.Height != 120 {
			t.Fatalf("field height = %v, want 120", field.Height)
		}
		if parent.Height != field.Height {
			t.Fatalf("field is %v, its parent %v", field, parent)
		}
	})

	t.Run("text max width in a row", func(t *testing.T) {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				core.View{TestID: "parent", Style: core.Style{RowByDefault: true, AlignItems: core.AlignStart},
					Children: []core.Node{
						core.Text{TestID: "field", Content: "a long line that will not fit",
							Style: core.Style{MaxWidth: core.Pt(80), WhiteSpace: core.WhiteSpaceNoWrap}},
					}},
			}}
		})
		parent, field := app.Find("id:parent").WindowFrame().Size, app.Find("id:field").WindowFrame().Size
		if field.Width != 80 {
			t.Fatalf("field width = %v, want 80", field.Width)
		}
		if parent.Width != field.Width {
			t.Fatalf("field is %v, its parent %v", field, parent)
		}
	})

	t.Run("leaf min height", func(t *testing.T) {
		app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				core.View{TestID: "parent", Children: []core.Node{
					core.Text{TestID: "field", Content: "x", Style: core.Style{MinHeight: core.Pt(80)}},
				}},
			}}
		})
		parent, field := app.Find("id:parent").WindowFrame().Size, app.Find("id:field").WindowFrame().Size
		if field.Height != 80 {
			t.Fatalf("field height = %v, want 80", field.Height)
		}
		if parent.Height != field.Height {
			t.Fatalf("field is %v, its parent %v", field, parent)
		}
	})
}
