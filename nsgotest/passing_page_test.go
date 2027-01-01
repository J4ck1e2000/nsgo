package nsgotest_test

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A page that slides away or is being covered takes no input, so a step goes to the view of the page in front that has the same name.
func TestStepsPassOverMovingPages(t *testing.T) {
	var nav *base.Nav[string]
	var pressed []string
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		nav = base.NewNav(cx, "list")
		return nav.Stack(core.Style{FlexGrow: 1}, func(_ *core.Scope, name string, _ func() int) base.NavPage {
			return base.NavPage{TestID: name, Children: []core.Node{
				core.View{Label: "Back", Role: core.RoleButton, Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}, OnPress: func(core.PressEvent) { pressed = append(pressed, name) }},
			}}
		})
	}, nsgotest.Size(400, 300), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	// What another goroutine finished moves the pages between two steps.
	move := func(what string, change func()) {
		t.Helper()
		app.Post(change)
		app.Settle()
		if n := len(app.Query("label:Back")); n != 2 {
			t.Fatalf("%s, %d pages show, not two in motion", what, n)
		}
		app.Press("label:Back")
	}
	move("as one opens", func() { nav.Push("item") })
	move("as another opens", func() { nav.Push("details") })
	move("as it closes", func() { nav.Pop(1) })
	if want := []string{"item", "details", "item"}; !slices.Equal(pressed, want) {
		t.Errorf("the steps pressed %q, not %q", pressed, want)
	}
}
