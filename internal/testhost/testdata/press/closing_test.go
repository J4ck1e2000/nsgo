package press_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"github.com/nsgo-dev/nsgo/ui"
)

// A dialog that closes between two steps takes presses until it has faded out: the next step waits for that, then presses what was behind it.
func TestPressBehindADialogThatAPostClosed(t *testing.T) {
	pressBehindClosedDialog(t, func(app *nsgotest.App, _ *core.Scope, closing func()) { app.Post(closing) })
}

func TestPressBehindADialogClosedDuringAWait(t *testing.T) {
	pressBehindClosedDialog(t, func(app *nsgotest.App, cx *core.Scope, closing func()) {
		var closed atomic.Bool
		go func() {
			time.Sleep(300 * time.Millisecond)
			cx.Post(func() { closing(); closed.Store(true) })
		}()
		app.WaitUntil(5*time.Second, closed.Load)
	})
}

func TestPressBehindADialogClosedWithNoStepRunning(t *testing.T) {
	pressBehindClosedDialog(t, func(_ *nsgotest.App, cx *core.Scope, closing func()) {
		posted := make(chan struct{})
		go func() { cx.Post(closing); close(posted) }()
		<-posted
	})
}

// pressBehindClosedDialog has closeDialog run closing on the app's goroutine, then presses the button behind the dialog.
func pressBehindClosedDialog(t *testing.T, closeDialog func(app *nsgotest.App, cx *core.Scope, closing func())) {
	t.Helper()
	var scope *core.Scope
	var open *core.Signal[bool]
	presses := 0
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope, open = cx, core.NewSignal(cx, true)
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			ui.Button{Text: "Behind", TestID: "behind", OnPress: func() { presses++ }},
			base.Dialog{Open: open.Get, Animation: core.ModalNone, TestID: "dialog",
				PopupStyle:  core.Style{Width: core.Pt(200), Height: core.Pt(100), Transition: core.Transition{Duration: 200 * time.Millisecond}},
				EndingStyle: core.Style{Opacity: core.Alpha(0)}},
		}}
	}, nsgotest.Size(400, 300))
	closeDialog(app, scope, func() { open.Set(false) })
	// PressAt goes to the frontmost view there headless too, where Press goes to the view it names.
	app.PressAt("id:behind", core.Point{X: 10, Y: 10})
	if presses != 1 {
		t.Fatalf("the button behind the closed dialog took %d presses, want 1", presses)
	}
}
