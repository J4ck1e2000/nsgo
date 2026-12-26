//go:build darwin && !ios

package macos

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Run passes recovered app panics to OnError and keeps the app running, and a
// failure core.Catch handles never reaches it (#5836).
func TestRunOnErrorReportsRecoveredPanics(t *testing.T) {
	var root atomic.Pointer[core.Scope]
	var mu sync.Mutex
	var got []error
	timer := time.AfterFunc(10*time.Second, func() {
		if cx := root.Load(); cx != nil {
			cx.Post(func() { cx.Quit() })
		}
	})
	defer timer.Stop()

	onMain(func() {
		Run(func(cx *core.Scope) core.Node {
			root.Store(cx)
			cx.Effect(func() { panic("effect boom") })
			return core.View{Children: []core.Node{
				core.Func(func(*core.Scope) core.Node { panic("component boom") }),
				core.Catch{
					Try: func(*core.Scope) core.Node { panic("caught boom") },
					Fallback: func(*core.Scope, error, func()) core.Node {
						return core.Text{Content: "caught"}
					},
				},
				core.Text{Content: "alive"},
			}}
		}, Options{
			Title: "OnError test", Width: 200, Height: 120, Hidden: true, SkipSingleInstance: true,
			OnError: func(err error) {
				mu.Lock()
				got = append(got, err)
				n := len(got)
				mu.Unlock()
				if n == 2 {
					if cx := root.Load(); cx != nil {
						cx.Post(func() { cx.Quit() })
					}
				}
			},
		})
	})
	timer.Stop()

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("OnError got %d failures (%v), want the component and effect panics only", len(got), got)
	}
	seen := map[string]bool{}
	for _, err := range got {
		var pe *core.PanicError
		if !errors.As(err, &pe) {
			t.Fatalf("OnError got %T (%v), want *core.PanicError", err, err)
		}
		if len(pe.Stack) == 0 {
			t.Errorf("PanicError for %v has no stack", pe.Value)
		}
		seen[pe.Value.(string)] = true
	}
	for _, want := range []string{"component boom", "effect boom"} {
		if !seen[want] {
			t.Errorf("OnError did not receive %q; got %v", want, got)
		}
	}
}
