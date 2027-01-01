//go:build ios && !tvos && nsgotest

package ios

import (
	"github.com/ebitengine/purego/objc"

	"github.com/nsgo-dev/nsgo/internal/platform/apple"
)

// SplitState is what a test reads of the surface's one split view.
type SplitState struct {
	// Found: there is one split with a controller in a window.
	Found bool
	// Collapsed is the controller's, DisplayMode its display mode, and
	// Pages how many pages the collapsed stack has.
	Collapsed   bool
	DisplayMode int
	Pages       int
	// Adopted: each column's box shows in the controller that shows the
	// column (a column of the expanded split, a page of the collapsed).
	Adopted bool
	// Joined: the stack of each column that has one is a child of the
	// controller that shows the column.
	Joined bool
	// Loop names the controllers of a parent chain that leads back to
	// itself, in which UIKit recurses until the stack overflows.
	Loop string
	// Widths are the controller's minimum, preferred and maximum primary
	// and supplementary column widths.
	Primary, Supplementary [3]float64
	// Button is the title of the header that carries the sidebar button,
	// and BackTitles the back button titles of the columns' top pages that
	// go back to a column.
	Button     string
	BackTitles map[int]string
	// Reported are the frames last reported.
	Reported map[string][]float64
	// ButtonLabel is what the sidebar button says.
	ButtonLabel string
	// Bars counts the navigation bars UIKit shows of its own in the split.
	Bars int
	// Moving is a compact stack transition under way, and Behind the color
	// behind the columns, 0xRRGGBBAA, UIKit's own at rest and 0 for clear.
	Moving bool
	Behind uint32
}

// Split reads the surface's split view.
func Split() SplitState {
	var st SplitState
	onMainSync(func() {
		var sp *splitView
		for _, s := range splitsOf {
			if s.controller != 0 && s.holder.Send(sel("window")) != 0 {
				sp = s
			}
		}
		if sp == nil {
			return
		}
		c := sp.controller
		st.Found = true
		st.Collapsed = objc.Send[bool](c, sel("isCollapsed"))
		st.DisplayMode = objc.Send[int](c, sel("displayMode"))
		st.Pages = int(objc.Send[uint](sp.compactNav.Send(sel("viewControllers")), sel("count")))
		st.Adopted, st.Joined = true, true
		describe := func(c objc.ID) string { return apple.GoString(c.Send(sel("description"))) }
		loops := func(c objc.ID) {
			for _, in := range parentLoop(c, func(c objc.ID) objc.ID { return c.Send(sel("parentViewController")) }) {
				st.Loop += describe(in) + " "
			}
		}
		loops(c)
		for _, at := range sp.columnsShown() {
			v := sp.s.viewOf(sp.boxes[at])
			if v == nil || v.native.Send(selSuperview) != sp.containers[sp.host(at)] {
				st.Adopted = false
			}
			loops(sp.host(at))
			if top := sp.topScreen(at); top != nil && top.bar != nil && top.bar.stack != nil {
				nav := top.bar.stack.nav
				loops(nav)
				if nav.Send(sel("parentViewController")) != sp.host(at) {
					st.Joined = false
				}
			}
		}
		for i, name := range []string{"minimum%sColumnWidth", "preferred%sColumnWidth", "maximum%sColumnWidth"} {
			st.Primary[i] = objc.Send[float64](c, sel(sprintf(name, "Primary")))
			if sp.triple { // UIKit throws for a split of two columns.
				st.Supplementary[i] = objc.Send[float64](c, sel(sprintf(name, "Supplementary")))
			}
		}
		if sp.item != 0 {
			st.ButtonLabel = apple.GoString(sp.item.Send(sel("accessibilityLabel")))
		}
		if sp.button != nil && sp.button.bar != nil {
			st.Button = sp.button.bar.config.Title
		}
		st.BackTitles = map[int]string{}
		for _, at := range sp.columnsShown() {
			if top := sp.topScreen(at); top != nil && top.bar != nil && top.bar.backShown && !top.bar.config.CanGoBack {
				st.BackTitles[at] = top.bar.backTitle
			}
		}
		st.Reported = sp.reported
		st.Moving = sp.compactMoving
		st.Behind = compactNavBehind(sp)
		var count func(objc.ID)
		count = func(v objc.ID) {
			if objc.Send[bool](v, sel("isKindOfClass:"), apple.Class("UINavigationBar")) && !objc.Send[bool](v, sel("isHidden")) {
				if navStacks[v] == nil {
					st.Bars++
				}
			}
			for _, sub := range apple.Subviews(v) {
				count(sub)
			}
		}
		count(c.Send(sel("view")))
	})
	return st
}

// SplitColumnsInWindow returns how many of the split's three column boxes are in a window, also once the split closed, until release.
func SplitColumnsInWindow() (columns func() int, release func()) {
	var boxes []objc.ID
	onMainSync(func() {
		for _, sp := range splitsOf {
			for _, id := range sp.boxes {
				if v := sp.s.viewOf(id); v != nil {
					boxes = append(boxes, v.native.Send(sel("retain")))
				}
			}
			return
		}
	})
	columns = func() (n int) {
		onMainSync(func() {
			for _, b := range boxes {
				if b.Send(sel("window")) != 0 {
					n++
				}
			}
		})
		return n
	}
	return columns, func() {
		onMainSync(func() {
			for _, b := range boxes {
				b.Send(selRelease)
			}
		})
	}
}

// SplitToggleSidebar presses the expanded split's sidebar button.
func SplitToggleSidebar() {
	onMainSync(func() {
		for _, sp := range splitsOf {
			if sp.item != 0 {
				sp.item.Send(sel("target")).Send(sel("nsgoToggleSidebar:"), sp.item)
				return
			}
		}
	})
}

// SplitGoBack presses the back button of the collapsed split's top page.
func SplitGoBack() bool {
	var ok bool
	onMainSync(func() {
		for _, sp := range splitsOf {
			if sp.controller == 0 || !sp.collapsed {
				continue
			}
			if top := sp.topScreen(sp.columnsShown()[sp.compactCount-1]); top != nil {
				ok = sp.s.splitGoBack(top)
			}
			return
		}
	})
	return ok
}

func sprintf(format, name string) string {
	for i := 0; i+1 < len(format); i++ {
		if format[i:i+2] == "%s" {
			return format[:i] + name + format[i+2:]
		}
	}
	return format
}
