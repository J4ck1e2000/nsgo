package engine

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// HostOptions.OnError receives each failure app code does not catch, as a
// *core.PanicError with the stack, and the app keeps running (#5836).
func TestHostOnErrorReportsRecoveredPanics(t *testing.T) {
	// A panic in a component's first run is recovered, reported once and
	// leaves the rest of the tree live.
	t.Run("component first run", func(t *testing.T) {
		p := &recorder{mounted: make(chan struct{}, 1)}
		errs := make(chan error, 4)
		var scope *core.Scope
		var alive *core.Signal[string]
		e := Start(p, func(cx *core.Scope) core.Node {
			scope = cx
			alive = core.NewSignal(cx, "before")
			return core.View{Children: []core.Node{
				core.Func(func(*core.Scope) core.Node {
					panic("component boom")
				}),
				core.Text{ContentFunc: alive.Get},
			}}
		}, onErrorOptions(errs))
		defer e.Close()

		requirePanicReport(t, errs, "component boom")
		assertNoExtraReports(t, errs, e)
		scope.Post(func() { alive.Set("after") })
		e.Sync()
		p.wait(t, "the app to keep running after the component panic", func() bool {
			return slices.Contains(slices.Collect(values(p.texts())), "after")
		})
	})

	// A panic in an effect is recovered, reported once and leaves the app
	// able to update.
	t.Run("effect", func(t *testing.T) {
		p := &recorder{mounted: make(chan struct{}, 1)}
		errs := make(chan error, 4)
		var scope *core.Scope
		var alive *core.Signal[string]
		e := Start(p, func(cx *core.Scope) core.Node {
			scope = cx
			alive = core.NewSignal(cx, "before")
			cx.Effect(func() { panic("effect boom") })
			return core.Text{ContentFunc: alive.Get}
		}, onErrorOptions(errs))
		defer e.Close()

		requirePanicReport(t, errs, "effect boom")
		assertNoExtraReports(t, errs, e)
		scope.Post(func() { alive.Set("after") })
		e.Sync()
		p.wait(t, "the app to keep running after the effect panic", func() bool {
			return slices.Contains(slices.Collect(values(p.texts())), "after")
		})
	})

	// A panic in an event handler is recovered, reported once and leaves
	// the app able to handle later changes.
	t.Run("event handler", func(t *testing.T) {
		p := &recorder{mounted: make(chan struct{}, 1)}
		errs := make(chan error, 4)
		var scope *core.Scope
		var alive *core.Signal[string]
		e := Start(p, func(cx *core.Scope) core.Node {
			scope = cx
			alive = core.NewSignal(cx, "before")
			return core.View{Children: []core.Node{
				core.View{TestID: "button", OnPress: func(core.PressEvent) { panic("handler boom") }},
				core.Text{ContentFunc: alive.Get},
			}}
		}, onErrorOptions(errs))
		defer e.Close()
		e.Sync()

		var button driver.NodeID
		p.mu.Lock()
		for _, b := range p.batches {
			for _, it := range b.Items {
				if it.Kind == driver.ItemViewProps && it.ViewProps.TestID == "button" {
					button = it.ID
				}
			}
		}
		p.mu.Unlock()
		if button == 0 {
			t.Fatal("the button did not mount")
		}
		e.Dispatch(driver.Event{Kind: driver.EventPress, ID: button})
		requirePanicReport(t, errs, "handler boom")
		assertNoExtraReports(t, errs, e)
		scope.Post(func() { alive.Set("after") })
		e.Sync()
		p.wait(t, "the app to keep running after the handler panic", func() bool {
			return slices.Contains(slices.Collect(values(p.texts())), "after")
		})
	})

	// A failure core.Catch handles never reaches OnError.
	t.Run("core.Catch", func(t *testing.T) {
		p := &recorder{mounted: make(chan struct{}, 1)}
		errs := make(chan error, 4)
		e := Start(p, func(cx *core.Scope) core.Node {
			return core.Catch{
				Try: func(*core.Scope) core.Node {
					panic("caught boom")
				},
				Fallback: func(_ *core.Scope, err error, _ func()) core.Node {
					return core.Text{Content: "fallback: " + err.Error()}
				},
			}
		}, onErrorOptions(errs))
		defer e.Close()
		e.Sync()
		assertNoExtraReports(t, errs, e)
		p.wait(t, "the Catch fallback to mount", func() bool {
			for _, s := range p.texts() {
				if len(s) >= len("fallback: panic: caught boom") &&
					s[:len("fallback: panic: caught boom")] == "fallback: panic: caught boom" {
					return true
				}
			}
			return false
		})
	})

	// Without an OnError handler, recovered panics still leave the app running.
	t.Run("without handler", func(t *testing.T) {
		p := &recorder{mounted: make(chan struct{}, 1)}
		var scope *core.Scope
		var alive *core.Signal[string]
		e := Start(p, func(cx *core.Scope) core.Node {
			scope = cx
			alive = core.NewSignal(cx, "before")
			return core.View{Children: []core.Node{
				core.Func(func(*core.Scope) core.Node { panic("unobserved") }),
				core.Text{ContentFunc: alive.Get},
			}}
		}, Options{Size: driver.Size{Width: 200, Height: 100}})
		defer e.Close()
		e.Sync()
		p.wait(t, "the app to mount without OnError", func() bool {
			return slices.Contains(slices.Collect(values(p.texts())), "before")
		})

		scope.Post(func() { alive.Set("after") })
		e.Sync()
		p.wait(t, "the app to keep running without OnError", func() bool {
			return slices.Contains(slices.Collect(values(p.texts())), "after")
		})
	})
}

func onErrorOptions(errs chan<- error) Options {
	return Options{
		Size: driver.Size{Width: 200, Height: 100},
		Host: HostOptions{Channel: NewHost(), OnError: func(err error) { errs <- err }},
	}
}

func requirePanicReport(t *testing.T, errs <-chan error, want string) {
	t.Helper()
	select {
	case err := <-errs:
		var pe *core.PanicError
		if !errors.As(err, &pe) {
			t.Fatalf("OnError got %T (%v), want *core.PanicError", err, err)
		}
		if pe.Value != want {
			t.Fatalf("PanicError.Value = %v, want %q", pe.Value, want)
		}
		if len(pe.Stack) == 0 {
			t.Fatal("PanicError.Stack is empty")
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("OnError did not report %q", want)
	}
}

func assertNoExtraReports(t *testing.T, errs <-chan error, e *Engine) {
	t.Helper()
	e.Sync()
	select {
	case err := <-errs:
		t.Fatalf("OnError reported an extra failure: %T (%v)", err, err)
	default:
	}
}
