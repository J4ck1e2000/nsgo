//go:build android || nsgoandroidhost

package android

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

type decorAfterGradients struct {
	filterFlags  byte
	hasMatrix    bool
	blur         driver.Points
	hasDrop      bool
	clipFlag     byte
	clipPoints   [12]driver.Points
	readClipPath bool
}

// parseDecorAfterGradients reads a writeDecor payload from the filter flags
// through the keyframes footer and asserts no bytes remain, so any missing or
// extra clip-path byte shows up as a desynchronized stream.
func parseDecorAfterGradients(t *testing.T, buf []byte, readClipPath bool) decorAfterGradients {
	t.Helper()
	r := reader{buf}
	for range 4 {
		_ = r.points() // corners
	}
	_ = r.byte() // borderStyle
	_, _, _, _ = r.points(), r.points(), r.u32(), r.byte()
	_, _ = r.float(), r.float()
	_, _, _, _ = r.points(), r.points(), r.points(), r.points()
	_ = r.byte() // blend
	nShadows := int(r.byte())
	for range nShadows {
		_, _, _, _, _, _ = r.points(), r.points(), r.points(), r.points(), r.u32(), r.byte()
	}
	nGradients := int(r.byte())
	for range nGradients {
		_ = r.byte()
		for range 9 {
			_ = r.float()
		}
		nStops := int(r.u32())
		for range nStops {
			_, _ = r.float(), r.u32()
		}
	}
	var got decorAfterGradients
	got.readClipPath = readClipPath
	got.filterFlags = r.byte()
	// Legacy prebuilt runtimes inspect only bit 0 of filterFlags.
	got.hasMatrix = got.filterFlags&1 != 0
	if got.hasMatrix {
		for range 20 {
			_ = r.float()
		}
	}
	got.blur = r.points()
	got.hasDrop = r.byte() != 0
	if got.hasDrop {
		_, _, _, _ = r.points(), r.points(), r.points(), r.u32()
	}
	if readClipPath {
		got.clipFlag = r.byte()
		if got.clipFlag != 0 {
			for i := range got.clipPoints {
				got.clipPoints[i] = r.points()
			}
		}
	}
	// Keyframes footer: duration, delay, iterations (3 u32) + step count byte.
	_, _, _ = r.u32(), r.u32(), r.u32()
	if steps := r.byte(); steps != 0 {
		t.Fatalf("keyframes steps = %d, want 0", steps)
	}
	if len(r.buf) != 0 {
		t.Fatalf("trailing decor bytes = %d, want 0 (wire stream desynced)", len(r.buf))
	}
	return got
}

// TestWriteDecorBackgroundClipTextWireCompat verifies that BackgroundClipText
// rides on bit 1 of writeDecor's existing filter-flags byte rather than adding
// a new byte, so older prebuilt classes.dex runtimes that test only bit 0 stay
// synchronized with the rest of the decor payload.
func TestWriteDecorBackgroundClipTextWireCompat(t *testing.T) {
	grad := driver.GradientPaint{
		Kind: driver.GradientLinear,
		X1:   1,
		Stops: []driver.GradientStop{
			{Offset: 0, Color: driver.RGB(0xff0000)},
			{Offset: 1, Color: driver.RGB(0x0000ff)},
		},
	}
	clipPath := &driver.ClipPath{Insets: driver.All(4)}

	for _, withColorFilter := range []bool{false, true} {
		filters := []driver.Filter{
			{Kind: driver.FilterBlur, Amount: 6},
			{Kind: driver.FilterDropShadow, Shadow: driver.BoxShadow{Offset: driver.Point{X: 1, Y: 2}, Blur: 4, Color: driver.RGB(0x112233)}},
		}
		if withColorFilter {
			filters = append(filters, driver.Filter{Kind: driver.FilterGrayscale, Amount: 1})
		}

		base := driver.ViewStyle{
			Background: driver.RGB(0x223344),
			Effects: &driver.Effects{
				Gradients: []driver.GradientPaint{grad},
				Filters:   filters,
				ClipPath:  clipPath,
			},
		}
		clipped := base
		e := *base.Effects
		e.BackgroundClipText = true
		clipped.Effects = &e

		var wBase, wClipped writer
		// Request featClipPath so the test covers the clip-path bytes too.
		writeDecorWithClipPath(&wBase, &base, false, false, false, true)
		writeDecorWithClipPath(&wClipped, &clipped, false, false, false, true)

		if len(wClipped.buf) != len(wBase.buf) {
			t.Fatalf("withColorFilter=%v: writeDecor length with BackgroundClipText = %d, want %d (must not add wire bytes)",
				withColorFilter, len(wClipped.buf), len(wBase.buf))
		}

		parsedBase := parseDecorAfterGradients(t, wBase.buf, true)
		parsedClip := parseDecorAfterGradients(t, wClipped.buf, true)

		if parsedBase.hasMatrix != withColorFilter || parsedClip.hasMatrix != withColorFilter {
			t.Fatalf("withColorFilter=%v: colorMatrix bit base=%v clip=%v", withColorFilter, parsedBase.hasMatrix, parsedClip.hasMatrix)
		}
		if parsedBase.filterFlags&2 != 0 {
			t.Fatalf("withColorFilter=%v: base filterFlags=%#x has clipText bit set", withColorFilter, parsedBase.filterFlags)
		}
		if parsedClip.filterFlags&2 == 0 {
			t.Fatalf("withColorFilter=%v: clipped filterFlags=%#x missing clipText bit 1", withColorFilter, parsedClip.filterFlags)
		}
		if parsedClip.filterFlags != parsedBase.filterFlags|2 {
			t.Fatalf("withColorFilter=%v: filterFlags base=%#x clip=%#x, want %#x", withColorFilter, parsedBase.filterFlags, parsedClip.filterFlags, parsedBase.filterFlags|2)
		}
		if parsedBase.blur != 6 || parsedClip.blur != 6 || !parsedBase.hasDrop || !parsedClip.hasDrop || parsedBase.clipFlag != 1 || parsedClip.clipFlag != 1 {
			t.Fatalf("withColorFilter=%v: post-flag fields corrupted: blur=(%v,%v) drop=(%v,%v) clipPath=(%d,%d)",
				withColorFilter, parsedBase.blur, parsedClip.blur, parsedBase.hasDrop, parsedClip.hasDrop, parsedBase.clipFlag, parsedClip.clipFlag)
		}
	}
}

// TestWriteDecorClipPathFeatureGating verifies that clip-path bytes are
// omitted entirely when the runtime did not negotiate featClipPath, so the
// prebuilt runtime that stops after the drop shadow stays aligned, and are
// written and round-trip when it is negotiated.
func TestWriteDecorClipPathFeatureGating(t *testing.T) {
	clipPath := &driver.ClipPath{
		Insets:    driver.Edges{Top: 1, Right: 2, Bottom: 3, Left: 4},
		Fractions: driver.Edges{Top: 0.1, Right: 0.2, Bottom: 0.3, Left: 0.4},
		Radii:     driver.Corners{TopLeft: 5, TopRight: 6, BottomRight: 7, BottomLeft: 8},
	}
	style := driver.ViewStyle{
		Background: driver.RGB(0x223344),
		Effects: &driver.Effects{
			Filters: []driver.Filter{
				{Kind: driver.FilterBlur, Amount: 6},
				{Kind: driver.FilterDropShadow, Shadow: driver.BoxShadow{Offset: driver.Point{X: 1, Y: 2}, Blur: 4, Color: driver.RGB(0x112233)}},
			},
			ClipPath: clipPath,
		},
	}

	var legacy, modern writer
	writeDecor(&legacy, &style)
	writeDecorWithClipPath(&modern, &style, false, false, false, true)

	// The new runtime gains the flag byte and 12 points (52 bytes).
	if len(modern.buf) != len(legacy.buf)+1+12*4 {
		t.Fatalf("modern len = %d, want legacy (%d) + 53", len(modern.buf), len(legacy.buf))
	}

	legacyParsed := parseDecorAfterGradients(t, legacy.buf, false)
	modernParsed := parseDecorAfterGradients(t, modern.buf, true)
	if modernParsed.clipFlag != 1 {
		t.Fatalf("modern clip path flag = %d, want 1", modernParsed.clipFlag)
	}
	want := [...]driver.Points{
		1, 2, 3, 4,
		0.1, 0.2, 0.3, 0.4,
		5, 6, 7, 8,
	}
	for i, w := range want {
		if modernParsed.clipPoints[i] != w {
			t.Errorf("clip point %d = %g, want %g", i, modernParsed.clipPoints[i], w)
		}
	}
	if legacyParsed.blur != 6 || legacyParsed.blur != modernParsed.blur ||
		legacyParsed.filterFlags != modernParsed.filterFlags ||
		legacyParsed.hasDrop != modernParsed.hasDrop {
		t.Fatalf("legacy and modern fields before the clip path differ: legacy=%+v modern=%+v", legacyParsed, modernParsed)
	}

	// With the feature negotiated and no clip path, a single 0 byte is still sent.
	var legacyNil, modernNil writer
	nilStyle := style
	e := *style.Effects
	e.ClipPath = nil
	nilStyle.Effects = &e
	writeDecor(&legacyNil, &nilStyle)
	writeDecorWithClipPath(&modernNil, &nilStyle, false, false, false, true)
	if len(modernNil.buf) != len(legacyNil.buf)+1 {
		t.Fatalf("modern nil clip path len = %d, want legacy (%d) + 1", len(modernNil.buf), len(legacyNil.buf))
	}
	if parsed := parseDecorAfterGradients(t, modernNil.buf, true); parsed.clipFlag != 0 {
		t.Fatalf("modern nil clip path flag = %d, want 0", parsed.clipFlag)
	}
}

// TestEncodeBatchClipPathFeatureGating verifies the feature reaches both the
// first batch's defaults and ItemViewStyle through encodeBatchWithFeatures,
// and that the defaults cache index covers the new bit.
func TestEncodeBatchClipPathFeatureGating(t *testing.T) {
	// All previous feature bits set plus clip path stays within the cache.
	oldDef := defaultsWithClipPath(true, true, true, true, true, true, true, true, true, false)
	newDef := defaultsWithClipPath(true, true, true, true, true, true, true, true, true, true)
	if len(newDef) != len(oldDef)+1 {
		t.Fatalf("defaultsWithClipPath(clip path) len = %d, want legacy (%d) + 1", len(newDef), len(oldDef))
	}

	vs := driver.DefaultViewStyle
	var effects driver.Effects
	if vs.Effects != nil {
		effects = *vs.Effects
	}
	effects.ClipPath = &driver.ClipPath{Insets: driver.All(4)}
	vs.Effects = &effects
	batch := &driver.MountBatch{
		Root:  1,
		Items: []driver.MountItem{{Kind: driver.ItemViewStyle, ID: 1, ViewStyle: &vs}},
	}
	var oldB, newB writer
	encodeBatchWithClipPath(&oldB, batch, true, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, nil, "", nil, nil, nil, nil)
	encodeBatchWithClipPath(&newB, batch, true, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, false, true, nil, "", nil, nil, nil, nil)
	// Modern adds 1 byte for the defaults' nil clip path and 49 for the item's
	// clip path (flag + 12 points); legacy adds none.
	if len(newB.buf) != len(oldB.buf)+50 {
		t.Fatalf("batch with featClipPath len = %d, want legacy (%d) + 50", len(newB.buf), len(oldB.buf))
	}
}
