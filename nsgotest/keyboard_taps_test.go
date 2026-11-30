package nsgotest

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestScrollKeyboardTaps(t *testing.T) {
	for _, tt := range []struct {
		name       string
		env        core.Environment
		mode       driver.KeyboardTaps
		nested     bool
		blurButton bool
		blurVacant bool
	}{
		{name: "Never", env: core.Environment{OS: core.OSIOS}, blurButton: true, blurVacant: true},
		{name: "Handled", env: core.Environment{OS: core.OSIOS}, mode: core.KeyboardTapsHandled, blurVacant: true},
		{name: "Always", env: core.Environment{OS: core.OSIOS, Idiom: core.IdiomTablet}, mode: core.KeyboardTapsAlways},
		{name: "OuterNever", env: core.Environment{OS: core.OSIOS}, mode: core.KeyboardTapsAlways, nested: true, blurButton: true, blurVacant: true},
		{name: "DefaultEnvironment"},
		{name: "Android", env: core.Environment{OS: core.OSAndroid}, blurButton: true},
		{name: "Desktop", env: core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var downs, ups, presses, blurs, holds int
			app := Start(t, func(*core.Scope) core.Node {
				row := core.Style{Width: core.Pt(120), Height: core.Pt(40)}
				form := core.Scroll{
					Style:    core.Style{Width: core.Pt(160), Height: core.Pt(200)},
					Behavior: core.ScrollBehavior{KeyboardShouldPersistTaps: tt.mode},
					Children: []core.Node{
						core.Input{TestID: "draft", Style: row, OnBlur: func() { blurs++ }},
						core.Input{TestID: "other", Style: row},
						core.View{TestID: "send", Role: core.RoleButton, Style: row,
							OnPressDown: func(core.PressEvent) { downs++ },
							OnPressUp:   func(core.PressEvent) { ups++ },
							OnPress:     func(core.PressEvent) { presses++ },
							OnLongPress: func(core.PressEvent) { holds++ },
							Children:    []core.Node{core.Text{Content: "Send"}}},
						core.View{TestID: "vacant", Style: row},
					},
				}
				if tt.nested {
					return core.Scroll{Children: []core.Node{form}}
				}
				return form
			}, Environment(tt.env))

			at := core.Point{X: 12, Y: 10}
			app.Type("draft", "Question")
			for _, action := range []struct {
				name string
				tap  func()
			}{
				{"Press", func() { app.Press("text:Send") }},
				{"PressAt", func() { app.PressAt("send", at) }},
				{"Touch", func() { app.Touch("send", at).Lift() }},
			} {
				app.Focus("draft")
				downs, ups, presses, blurs = 0, 0, 0, 0
				action.tap()
				wantBlur := tt.blurButton && (tt.env.OS != core.OSAndroid || action.name != "Touch")
				wantBlurs := 0
				if wantBlur {
					wantBlurs = 1
				}
				if downs != 1 || ups != 1 || presses != 1 || blurs != wantBlurs || app.Find("draft").Focused == wantBlur {
					t.Fatalf("%s: down/up/press = %d/%d/%d, blur = %d, focused = %v; want each press event once, blur %d, focused %v",
						action.name, downs, ups, presses, blurs, app.Find("draft").Focused, wantBlurs, !wantBlur)
				}
			}
			if tt.blurButton && tt.env.OS == core.OSIOS {
				app.Focus("draft")
				app.Touch("send", at).Cancel()
				finger := app.Touch("send", at)
				finger.Hold(time.Second)
				finger.Lift()
				if presses != 1 || holds != 1 || !app.Find("draft").Focused {
					t.Fatal("a cancelled touch or a long hold was treated as a keyboard tap")
				}
			}
			app.Focus("draft")
			app.Touch("vacant", at).Lift()
			if got := app.Find("draft").Focused; got == tt.blurVacant {
				t.Fatalf("focus after tapping empty space = %v, want %v", got, !tt.blurVacant)
			}
			if tt.env.OS == core.OSIOS {
				app.Focus("draft")
				app.Touch("other", at).Lift()
				if app.Find("draft").Focused || !app.Find("other").Focused {
					t.Fatal("tapping another editor did not transfer focus")
				}
				app.PressAt("vacant", at)
				if got := app.Find("other").Focused; got == tt.blurVacant {
					t.Fatalf("focus after PressAt on empty space = %v, want %v", got, !tt.blurVacant)
				}
			}
		})
	}
}
