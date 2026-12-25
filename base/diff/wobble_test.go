package diff

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// diffWobblePatch has adjacent lines on both sides for a drag to select.
const diffWobblePatch = "diff --git a/f b/f\n--- a/f\n+++ b/f\n@@ -1,3 +1,3 @@\n a\n-b\n+c\n d\n"

var diffPressForms = []struct {
	name    string
	env     core.Environment
	pointer core.PointerKind
}{
	{"mouse", core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}, core.PointerMouse},
	{"touchscreen", core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}, core.PointerTouch},
}

// TestDiffLineNumberPressThroughAWobble presses a line number with a pointer
// that moves a little before its release: the number still takes the press.
func TestDiffLineNumberPressThroughAWobble(t *testing.T) {
	for _, form := range diffPressForms {
		wobbles := []core.Point{{}, {X: 2}}
		if form.pointer == core.PointerTouch {
			wobbles = append(wobbles, core.Point{X: 6})
		}
		for _, by := range wobbles {
			t.Run(form.name+"/"+diffPointName(by), func(t *testing.T) {
				pressed := 0
				app := nsgotest.Start(t, func(*core.Scope) core.Node {
					return DiffView{Patch: func() string { return twoFiles }, OnLineNumberPress: func(Line) { pressed++ },
						Style: core.Style{Width: core.Pt(800), Height: core.Pt(400)}}
				}, nsgotest.Size(800, 400), nsgotest.Environment(form.env))

				v := app.Find("text:/^1$/ >> nth=1")
				at := core.Point{X: v.Frame.Size.Width / 2, Y: v.Frame.Size.Height / 2}
				f := app.TouchWith("text:/^1$/ >> nth=1", at, core.PointerState{Pointer: form.pointer})
				if by != (core.Point{}) {
					f.Move(core.Point{X: at.X + by.X, Y: at.Y + by.Y})
				}
				f.Lift()
				app.Settle()
				if pressed != 1 {
					t.Errorf("moved by %v: %d presses, want 1", by, pressed)
				}
			})
		}
	}
}

// TestDiffLineNumberDragSelectsLines drags down the numbers: leaving the
// number it started on takes the drag and extends the selected lines.
func TestDiffLineNumberDragSelectsLines(t *testing.T) {
	for _, form := range diffPressForms {
		t.Run(form.name, func(t *testing.T) {
			var last *LineRange
			app := nsgotest.Start(t, func(*core.Scope) core.Node {
				return DiffView{Patch: func() string { return diffWobblePatch },
					OnLineSelectionChange: func(r *LineRange) {
						if r != nil {
							c := *r
							last = &c
						}
					},
					Style: core.Style{Width: core.Pt(800), Height: core.Pt(400)}}
			}, nsgotest.Size(800, 400), nsgotest.Environment(form.env))

			v := app.Find("text:/^1$/ >> nth=0")
			at := core.Point{X: v.Frame.Size.Width / 2, Y: v.Frame.Size.Height / 2}
			f := app.TouchWith("text:/^1$/ >> nth=0", at, core.PointerState{Pointer: form.pointer})
			f.Move(core.Point{X: at.X, Y: at.Y + 30})
			f.Lift()
			app.Settle()
			if last == nil || last.Start == last.End {
				t.Errorf("a drag selected %v, want a range", last)
			}
		})
	}
}

func diffPointName(p core.Point) string {
	switch p {
	case (core.Point{}):
		return "still"
	case (core.Point{X: 2}):
		return "x2"
	case (core.Point{X: 6}):
		return "x6"
	}
	return "moved"
}
