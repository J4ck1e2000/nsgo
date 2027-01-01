package nsgotest_test

import (
	"runtime"
	"strconv"
	"testing"
	"time"
	"weak"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// A suite of many parallel subtests keeps no app of those that ended: together they would take gigabytes.
func TestEndedSubtestsReleaseTheirApps(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("headless: the apps start beside each other")
	}
	t.Run("apps", func(t *testing.T) {
		apps := make([]weak.Pointer[nsgotest.App], 3)
		// It runs once every subtest ended, while t still has them.
		t.Cleanup(func() {
			for i, app := range apps {
				for deadline := time.Now().Add(5 * time.Second); app.Value() != nil; time.Sleep(time.Millisecond) {
					if time.Now().After(deadline) {
						t.Errorf("the app of subtest %d is still in memory", i)
						break
					}
					runtime.GC()
				}
			}
		})
		for i := range apps {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				app := nsgotest.Start(t, func(*core.Scope) core.Node {
					return core.View{Label: "Save", Role: core.RoleButton, Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}, OnPress: func(core.PressEvent) {}}
				}, nsgotest.Size(200, 100))
				app.Press("label:Save")
				apps[i] = weak.Make(app)
			})
		}
	})
}
