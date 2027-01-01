//go:build linux && !android

package linux

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// TestPopupBackdropBlurSyncsSubtreeAndSkipsSelfBlur verifies that an
// overlayPopup collects rounded/clipped material boxes from its subtree,
// skips GSK in-tree self-blur only while compositor popup blur is active,
// suppresses blur while unplaced during a compositor flip, avoids redundant
// calls when unchanged, and clears the blur region when material views hide,
// switch back to BackdropUltraThin, or close.
func TestPopupBackdropBlurSyncsSubtreeAndSkipsSelfBlur(t *testing.T) {
	prevMode := activePopupBlurModeFn
	prevSupported := popupBlurSupportedFn
	prevApplyX11 := applyX11PopupBlurFn
	prevApplyWL := applyWaylandPopupBlurFn
	prevNative := gtkWidgetGetNative
	prevSurf := gtkNativeGetSurface
	prevSurfXform := gtkNativeGetSurfaceTransform
	prevCompute := gtkWidgetComputePoint
	prevScale := gtkWidgetGetScaleFactor
	prevDraw := gtkWidgetQueueDraw
	t.Cleanup(func() {
		activePopupBlurModeFn = prevMode
		popupBlurSupportedFn = prevSupported
		applyX11PopupBlurFn = prevApplyX11
		applyWaylandPopupBlurFn = prevApplyWL
		gtkWidgetGetNative = prevNative
		gtkNativeGetSurface = prevSurf
		gtkNativeGetSurfaceTransform = prevSurfXform
		gtkWidgetComputePoint = prevCompute
		gtkWidgetGetScaleFactor = prevScale
		gtkWidgetQueueDraw = prevDraw
	})

	const (
		popoverW     uintptr = 501
		painterW     uintptr = 502
		popupSurface uintptr = 503
	)

	mode := popupBlurX11KDE
	activePopupBlurModeFn = func() popupBlurMode { return mode }
	popupBlurSupportedFn = func() bool { return mode != popupBlurNone }
	gtkWidgetGetNative = func(w uintptr) uintptr {
		if w == popoverW {
			return popoverW
		}
		return 0
	}
	gtkNativeGetSurface = func(n uintptr) uintptr {
		if n == popoverW {
			return popupSurface
		}
		return 0
	}
	gtkNativeGetSurfaceTransform = func(_ uintptr, x, y *float64) { *x, *y = 4, 6 }
	gtkWidgetComputePoint = func(src, dst uintptr, _, out *graphenePoint) int32 {
		if src == painterW && dst == popoverW {
			out.x, out.y = 2, 3
			return 1
		}
		return 0
	}
	scaleFactor := int32(2)
	gtkWidgetGetScaleFactor = func(uintptr) int32 { return scaleFactor }
	gtkWidgetQueueDraw = func(uintptr) {}

	var x11Calls [][]popupBlurRect
	applyX11PopupBlurFn = func(surface uintptr, rects []popupBlurRect) bool {
		if surface != popupSurface {
			t.Fatalf("X11 blur surface = %d, want %d", surface, popupSurface)
		}
		x11Calls = append(x11Calls, slices.Clone(rects))
		return true
	}
	type wlCall struct {
		kwin  bool
		rects []popupBlurRect
	}
	var wlCalls []wlCall
	applyWaylandPopupBlurFn = func(_ *overlayPopup, surface uintptr, kwin bool, rects []popupBlurRect) {
		if surface != popupSurface {
			t.Fatalf("Wayland blur surface = %d, want %d", surface, popupSurface)
		}
		wlCalls = append(wlCalls, wlCall{kwin: kwin, rects: slices.Clone(rects)})
	}

	blurEffects := &driver.Effects{BackdropFilters: []driver.Filter{{Kind: driver.FilterBlur, Amount: 20}}}
	root := &view{id: 1}
	overlay := &view{
		id:          2,
		parent:      root,
		frame:       driver.Bounds{Origin: driver.Point{X: 40, Y: 180}, Size: driver.Size{Width: 120, Height: 100}},
		allocOrigin: driver.Point{X: 40, Y: 180},
		style:       &driver.ViewStyle{Opacity: 1},
		props:       &driver.ViewProps{BeyondWindow: true},
	}
	child := &view{
		id:     3,
		parent: overlay,
		frame:  driver.Bounds{Origin: driver.Point{X: 10, Y: 15}, Size: driver.Size{Width: 80, Height: 50}},
		style: &driver.ViewStyle{
			Opacity:  1,
			Effects:  blurEffects,
			Material: driver.BackdropRegular,
		},
	}
	inWindow := &view{
		id:     4,
		parent: root,
		frame:  driver.Bounds{Origin: driver.Point{X: 0, Y: 0}, Size: driver.Size{Width: 50, Height: 50}},
		style: &driver.ViewStyle{
			Opacity:  1,
			Effects:  blurEffects,
			Material: driver.BackdropRegular,
		},
	}
	overlay.children = []*view{child}
	root.children = []*view{overlay, inWindow}

	w := &window{
		root:  root.id,
		views: []*view{nil, root, overlay, child, inWindow},
	}
	p := &overlayPopup{
		w:          w,
		v:          overlay,
		popover:    popoverW,
		painter:    painterW,
		node:       1,
		nodeOrigin: overlay.allocOrigin,
		marginX:    12,
		marginY:    12,
		realized:   true,
		blurReady:  true,
	}
	w.overlayPopups = []*overlayPopup{p}

	// Only material views inside an open popup skip GSK self-blur, and only when popup blur is supported.
	if !w.skipsPopupMaterialBackdrop(child, child.style) {
		t.Fatal("child material view inside popup should skip GSK self-blur when popup blur is supported")
	}
	if w.skipsPopupMaterialBackdrop(inWindow, inWindow.style) {
		t.Fatal("in-window material view must not skip GSK self-blur")
	}

	// 1. Initial X11 sync at 2x scale:
	// painter offset on surface = (4+2, 6+3) = (6, 9)
	// child in painter = (marginX + 10, marginY + 15) = (22, 27), size (80, 50)
	// on surface logical = (28, 36, 80, 50) -> 2x X11 pixels = (56, 72, 160, 100).
	p.syncBackdropBlur()
	wantX11 := []popupBlurRect{{X: 56, Y: 72, Width: 160, Height: 100}}
	if len(x11Calls) != 1 || !slices.Equal(x11Calls[0], wantX11) {
		t.Fatalf("initial X11 blur calls = %+v, want [%+v]", x11Calls, wantX11)
	}

	// Repeated sync without changes makes no extra call.
	p.syncBackdropBlur()
	if len(x11Calls) != 1 {
		t.Fatalf("unchanged sync made %d X11 calls, want 1", len(x11Calls))
	}

	// 2. Flipping unplaced suppresses blur; landing restores it.
	p.setUnplaced(true)
	if len(x11Calls) != 2 || len(x11Calls[1]) != 0 {
		t.Fatalf("setUnplaced(true) X11 calls = %+v, want empty region", x11Calls)
	}
	p.setUnplaced(false)
	if len(x11Calls) != 3 || !slices.Equal(x11Calls[2], wantX11) {
		t.Fatalf("setUnplaced(false) X11 calls = %+v, want restored %+v", x11Calls, wantX11)
	}

	// 3. Resizing the child updates the region.
	child.frame.Size = driver.Size{Width: 90, Height: 60}
	p.syncBackdropBlur()
	wantResized := []popupBlurRect{{X: 56, Y: 72, Width: 180, Height: 120}}
	if len(x11Calls) != 4 || !slices.Equal(x11Calls[3], wantResized) {
		t.Fatalf("resized X11 calls = %+v, want %+v", x11Calls, wantResized)
	}

	// 4. Clearing material to BackdropUltraThin deletes the X11 property.
	child.ownStyle().Material = driver.BackdropUltraThin
	p.syncBackdropBlur()
	if len(x11Calls) != 5 || len(x11Calls[4]) != 0 {
		t.Fatalf("cleared material X11 calls = %+v, want empty region", x11Calls)
	}
	// Further sync while inactive does not spam empty deletes.
	p.syncBackdropBlur()
	if len(x11Calls) != 5 {
		t.Fatalf("inactive sync sent %d X11 calls, want 5", len(x11Calls))
	}

	// 5. Wayland wl_region uses logical surface coordinates (scale 1, even when scaleFactor == 2).
	mode = popupBlurWaylandKWin
	child.ownStyle().Material = driver.BackdropThin
	p.syncBackdropBlur()
	wantWL := []popupBlurRect{{X: 28, Y: 36, Width: 90, Height: 60}}
	if len(wlCalls) != 1 || !wlCalls[0].kwin || !slices.Equal(wlCalls[0].rects, wantWL) {
		t.Fatalf("Wayland KWin blur calls = %+v, want kwin=true rects=%+v", wlCalls, wantWL)
	}

	// 6. Without compositor blur support, skipsPopupMaterialBackdrop turns false.
	mode = popupBlurNone
	if w.skipsPopupMaterialBackdrop(child, child.style) {
		t.Fatal("skipsPopupMaterialBackdrop remained true when popup blur unsupported")
	}
	p.releaseBackdropBlur(true)
}

// TestWaylandPopupBlurWireProtocols connects libwayland-client.so.0 over an
// in-process AF_UNIX socketpair to verify the exact Wayland wire marshaling
// for both ext_background_effect_manager_v1 and org_kde_kwin_blur_manager.
func TestWaylandPopupBlurWireProtocols(t *testing.T) {
	if !bindWaylandPopupBlurProtocol() {
		t.Skip("libwayland-client.so.0 unavailable")
	}
	var (
		connectFD  func(fd int32) uintptr
		disconnect func(display uintptr)
	)
	for name, fn := range map[string]any{
		"wl_display_connect_to_fd": &connectFD,
		"wl_display_disconnect":    &disconnect,
	} {
		sym, err := purego.Dlsym(wlClient.lib, name)
		if err != nil {
			t.Skipf("%s unavailable: %v", name, err)
		}
		purego.RegisterFunc(fn, sym)
	}

	t.Run("ext_background_effect_manager_v1", func(t *testing.T) {
		srv := startMockWaylandBlurServer(t, true, extBackgroundEffectCapBlur, false)
		display := connectFD(int32(srv.clientFD))
		if display == 0 {
			t.Fatal("wl_display_connect_to_fd failed")
		}
		defer func() {
			disconnect(display)
			srv.stop()
		}()

		s := discoverWaylandPopupBlurOn(display, true, true)
		if s == nil {
			t.Fatal("discoverWaylandPopupBlurOn returned nil")
		}
		defer s.close()
		if s.extManager == 0 || s.extCaps != extBackgroundEffectCapBlur {
			t.Fatalf("extManager=%#x extCaps=%d, want non-zero and %d", s.extManager, s.extCaps, extBackgroundEffectCapBlur)
		}

		wlSurf := wlClient.marshal(s.compositor, 0, wlPopupBlurAPI.wlSurface, 1, 0, unsafe.SliceData([]uintptr{0}))
		if wlSurf == 0 {
			t.Fatal("wl_compositor.create_surface returned 0")
		}
		defer wlClient.marshal(wlSurf, 0, nil, 1, 1, nil)

		sb := s.newSurfaceBlur(wlSurf, false)
		if sb == nil {
			t.Fatal("newSurfaceBlur returned nil")
		}
		want := []popupBlurRect{{X: 12, Y: 14, Width: 120, Height: 80}, {X: 20, Y: 94, Width: 104, Height: 4}}
		sb.apply(want)
		wlClient.roundtrip(display, s.queue)

		srv.mu.Lock()
		gotRegions := slices.Clone(srv.extBlurRegions)
		srv.mu.Unlock()
		if len(gotRegions) != 1 || !slices.Equal(gotRegions[0], want) {
			t.Fatalf("ext set_blur_region = %+v, want [%+v]", gotRegions, want)
		}

		// Clearing sends set_blur_region(NULL).
		sb.apply(nil)
		wlClient.roundtrip(display, s.queue)
		srv.mu.Lock()
		gotRegions = slices.Clone(srv.extBlurRegions)
		srv.mu.Unlock()
		if len(gotRegions) != 2 || gotRegions[1] != nil {
			t.Fatalf("ext clear set_blur_region = %+v, want nil second entry", gotRegions)
		}

		sb.close(true)
		wlClient.roundtrip(display, s.queue)
		srv.mu.Lock()
		destroyed := srv.extSurfaceDestroyed
		srv.mu.Unlock()
		if !destroyed {
			t.Fatal("ext_background_effect_surface_v1.destroy was not received")
		}
	})

	t.Run("org_kde_kwin_blur_manager", func(t *testing.T) {
		srv := startMockWaylandBlurServer(t, false, 0, true)
		display := connectFD(int32(srv.clientFD))
		if display == 0 {
			t.Fatal("wl_display_connect_to_fd failed")
		}
		defer func() {
			disconnect(display)
			srv.stop()
		}()

		s := discoverWaylandPopupBlurOn(display, true, true)
		if s == nil {
			t.Fatal("discoverWaylandPopupBlurOn returned nil")
		}
		defer s.close()
		if s.kwinManager == 0 {
			t.Fatal("kwinManager was not bound")
		}

		wlSurf := wlClient.marshal(s.compositor, 0, wlPopupBlurAPI.wlSurface, 1, 0, unsafe.SliceData([]uintptr{0}))
		if wlSurf == 0 {
			t.Fatal("wl_compositor.create_surface returned 0")
		}
		defer wlClient.marshal(wlSurf, 0, nil, 1, 1, nil)

		sb := s.newSurfaceBlur(wlSurf, true)
		if sb == nil {
			t.Fatal("newSurfaceBlur(kwin) returned nil")
		}
		want := []popupBlurRect{{X: 16, Y: 18, Width: 140, Height: 90}}
		sb.apply(want)
		wlClient.roundtrip(display, s.queue)

		srv.mu.Lock()
		committed := slices.Clone(srv.kwinCommitted)
		srv.mu.Unlock()
		if len(committed) != 1 || !slices.Equal(committed[0], want) {
			t.Fatalf("kwin set_region+commit = %+v, want [%+v]", committed, want)
		}

		// Clearing releases org_kde_kwin_blur and calls org_kde_kwin_blur_manager.unset(surface)
		// rather than passing a NULL region (which blurs the whole surface in KWin).
		sb.apply(nil)
		wlClient.roundtrip(display, s.queue)
		srv.mu.Lock()
		released := srv.kwinReleased
		unsets := srv.kwinUnsets
		srv.mu.Unlock()
		if !released || unsets != 1 {
			t.Fatalf("kwin clear: released=%v unsets=%d, want true and 1", released, unsets)
		}
	})
}

type mockWaylandBlurServer struct {
	clientFD int
	serverF  *os.File
	done     chan struct{}

	mu                  sync.Mutex
	extBlurRegions      [][]popupBlurRect
	extSurfaceDestroyed bool
	kwinCommitted       [][]popupBlurRect
	kwinReleased        bool
	kwinUnsets          int
}

func startMockWaylandBlurServer(t *testing.T, advExt bool, extCaps uint32, advKWin bool) *mockWaylandBlurServer {
	t.Helper()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatalf("Socketpair: %v", err)
	}
	srv := &mockWaylandBlurServer{
		clientFD: fds[0],
		serverF:  os.NewFile(uintptr(fds[1]), "wayland-mock-server"),
		done:     make(chan struct{}),
	}
	go srv.serve(advExt, extCaps, advKWin)
	return srv
}

func (s *mockWaylandBlurServer) stop() {
	_ = s.serverF.Close()
	<-s.done
}

func (s *mockWaylandBlurServer) serve(advExt bool, extCaps uint32, advKWin bool) {
	defer close(s.done)
	var (
		registryID   uint32
		compositorID uint32
		extMgrID     uint32
		extSurfID    uint32
		kwinMgrID    uint32
		kwinBlurID   uint32
		regions      = map[uint32][]popupBlurRect{}
		kwinPending  []popupBlurRect
		serial       uint32 = 1
	)

	send := func(objID uint32, opcode uint16, payload []byte) bool {
		hdr := make([]byte, 8+len(payload))
		binary.NativeEndian.PutUint32(hdr[0:4], objID)
		binary.NativeEndian.PutUint32(hdr[4:8], uint32(len(hdr))<<16|uint32(opcode))
		copy(hdr[8:], payload)
		_, err := s.serverF.Write(hdr)
		return err == nil
	}
	sendU32 := func(objID uint32, opcode uint16, v uint32) bool {
		var b [4]byte
		binary.NativeEndian.PutUint32(b[:], v)
		return send(objID, opcode, b[:])
	}
	sendDeleteID := func(id uint32) bool {
		return sendU32(1, 1, id)
	}
	encodeString := func(str string) []byte {
		rawLen := len(str) + 1
		padded := (rawLen + 3) &^ 3
		buf := make([]byte, 4+padded)
		binary.NativeEndian.PutUint32(buf[0:4], uint32(rawLen))
		copy(buf[4:], str)
		return buf
	}
	sendGlobal := func(name uint32, iface string, version uint32) bool {
		strBytes := encodeString(iface)
		buf := make([]byte, 4+len(strBytes)+4)
		binary.NativeEndian.PutUint32(buf[0:4], name)
		copy(buf[4:], strBytes)
		binary.NativeEndian.PutUint32(buf[4+len(strBytes):], version)
		return send(registryID, 0, buf)
	}
	decodeString := func(b []byte) (string, int) {
		if len(b) < 4 {
			return "", len(b)
		}
		n := int(binary.NativeEndian.Uint32(b[0:4]))
		padded := (n + 3) &^ 3
		if n <= 0 || 4+padded > len(b) {
			return "", len(b)
		}
		return string(b[4 : 4+n-1]), 4 + padded
	}

	var hdr [8]byte
	for {
		if _, err := io.ReadFull(s.serverF, hdr[:]); err != nil {
			return
		}
		objID := binary.NativeEndian.Uint32(hdr[0:4])
		word := binary.NativeEndian.Uint32(hdr[4:8])
		size := int(word >> 16)
		opcode := uint16(word & 0xffff)
		if size < 8 {
			return
		}
		payload := make([]byte, size-8)
		if len(payload) > 0 {
			if _, err := io.ReadFull(s.serverF, payload); err != nil {
				return
			}
		}

		switch {
		case objID == 1 && opcode == 1: // wl_display.get_registry
			registryID = binary.NativeEndian.Uint32(payload[0:4])
			if !sendGlobal(1, "wl_compositor", 4) {
				return
			}
			if advExt && !sendGlobal(2, ProtoExtBackgroundEffect, 1) {
				return
			}
			if advKWin && !sendGlobal(3, ProtoKDEKWinBlurManager, 1) {
				return
			}
		case objID == 1 && opcode == 0: // wl_display.sync
			cbID := binary.NativeEndian.Uint32(payload[0:4])
			serial++
			if !sendU32(cbID, 0, serial) || !sendDeleteID(cbID) {
				return
			}
		case objID == registryID && opcode == 0: // wl_registry.bind
			iface, off := decodeString(payload[4:])
			newID := binary.NativeEndian.Uint32(payload[4+off+4 : 4+off+8])
			switch iface {
			case "wl_compositor":
				compositorID = newID
			case ProtoExtBackgroundEffect:
				extMgrID = newID
				if !sendU32(extMgrID, 0, extCaps) {
					return
				}
			case ProtoKDEKWinBlurManager:
				kwinMgrID = newID
			}
		case objID == compositorID && opcode == 0: // wl_compositor.create_surface
			// surface ID created
		case objID == compositorID && opcode == 1: // wl_compositor.create_region
			regID := binary.NativeEndian.Uint32(payload[0:4])
			regions[regID] = nil
		case objID != 0 && regionsContains(regions, objID):
			switch opcode {
			case 0: // wl_region.destroy
				if !sendDeleteID(objID) {
					return
				}
			case 1: // wl_region.add
				r := popupBlurRect{
					X:      int32(binary.NativeEndian.Uint32(payload[0:4])),
					Y:      int32(binary.NativeEndian.Uint32(payload[4:8])),
					Width:  int32(binary.NativeEndian.Uint32(payload[8:12])),
					Height: int32(binary.NativeEndian.Uint32(payload[12:16])),
				}
				regions[objID] = append(regions[objID], r)
			}
		case extMgrID != 0 && objID == extMgrID:
			switch opcode {
			case 0: // destroy
				if !sendDeleteID(extMgrID) {
					return
				}
			case 1: // get_background_effect
				extSurfID = binary.NativeEndian.Uint32(payload[0:4])
			}
		case extSurfID != 0 && objID == extSurfID:
			switch opcode {
			case 0: // destroy
				s.mu.Lock()
				s.extSurfaceDestroyed = true
				s.mu.Unlock()
				if !sendDeleteID(extSurfID) {
					return
				}
			case 1: // set_blur_region
				regID := binary.NativeEndian.Uint32(payload[0:4])
				s.mu.Lock()
				if regID == 0 {
					s.extBlurRegions = append(s.extBlurRegions, nil)
				} else {
					s.extBlurRegions = append(s.extBlurRegions, slices.Clone(regions[regID]))
				}
				s.mu.Unlock()
			}
		case kwinMgrID != 0 && objID == kwinMgrID:
			switch opcode {
			case 0: // create
				kwinBlurID = binary.NativeEndian.Uint32(payload[0:4])
				kwinPending = nil
			case 1: // unset
				s.mu.Lock()
				s.kwinUnsets++
				s.mu.Unlock()
			}
		case kwinBlurID != 0 && objID == kwinBlurID:
			switch opcode {
			case 0: // commit
				s.mu.Lock()
				s.kwinCommitted = append(s.kwinCommitted, slices.Clone(kwinPending))
				s.mu.Unlock()
			case 1: // set_region
				regID := binary.NativeEndian.Uint32(payload[0:4])
				if regID == 0 {
					kwinPending = nil
				} else {
					kwinPending = slices.Clone(regions[regID])
				}
			case 2: // release
				s.mu.Lock()
				s.kwinReleased = true
				s.mu.Unlock()
				if !sendDeleteID(kwinBlurID) {
					return
				}
			}
		}
	}
}

func regionsContains(m map[uint32][]popupBlurRect, id uint32) bool {
	_, ok := m[id]
	return ok
}

// TestX11PopupBackdropMaterialSetsBlurBehindRegion exercises Environment.PopupMaterials
// and _KDE_NET_WM_BLUR_BEHIND_REGION on a real GtkPopover's X11 window:
//
//   - X11 with a compositing manager and no window manager reports PopupMaterials == false;
//   - a composited EWMH WM without _KDE_NET_WM_BLUR_BEHIND_REGION still reports
//     PopupMaterials == false and leaves the popup's XID without blur hints;
//   - once the composited WM advertises _KDE_NET_WM_BLUR_BEHIND_REGION in
//     _NET_SUPPORTED, PopupMaterials becomes true, a rounded BeyondWindow
//     Overlay with BackdropRegular writes rounded CARDINAL rectangles on the
//     popover's XID while skipping GSK self-blur, updates them on resize, and
//     deletes the property when the material reverts to BackdropUltraThin.
func TestX11PopupBackdropMaterialSetsBlurBehindRegion(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a window")
	}
	if err := openLibs(); err != nil {
		t.Skip(err)
	}
	if !bindDesktopXlib() {
		t.Skip("no libX11")
	}
	lib, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if err != nil {
		t.Skip(err)
	}
	var (
		setSelectionOwner func(display, selection, owner, time uintptr) int32
		getSelectionOwner func(display, selection uintptr) uintptr
	)
	purego.RegisterLibFunc(&setSelectionOwner, lib, "XSetSelectionOwner")
	purego.RegisterLibFunc(&getSelectionOwner, lib, "XGetSelectionOwner")

	x := &desktopXlib
	display := x.openDisplay(nil)
	if display == 0 {
		t.Skip("cannot open X11 display")
	}
	t.Cleanup(func() { x.closeDisplay(display) })
	root := x.rootWindow(display)
	atom := func(name string) uintptr { return x.internAtom(display, cstr(name), 0) }
	checkAtom := atom("_NET_SUPPORTING_WM_CHECK")
	cmAtom := atom("_NET_WM_CM_S0")

	// GTK before 4.20 looks for a compositing manager only as it opens the display, so this process stands in as one and a second one runs the test.
	const composited = "NSGO_TEST_X11_COMPOSITED"
	if os.Getenv(composited) == "" {
		// Leave a screen alone that a window manager or a compositing manager already owns.
		var actualType uintptr
		var format int32
		var nItems, after uint
		var raw *byte
		x.getProperty(display, root, checkAtom, 0, 1, 0, desktopXAWindow, &actualType, &format, &nItems, &after, &raw)
		if raw != nil {
			x.free(raw)
		}
		if nItems != 0 || getSelectionOwner(display, cmAtom) != 0 {
			t.Skip("an external X11 window/compositing manager owns this screen")
		}
		cm := x.createWindow(display, root, 0, 0, 1, 1, 0, 0, 0)
		setSelectionOwner(display, cmAtom, cm, 0)
		x.sync(display, 0)
		t.Cleanup(func() {
			x.destroyWindow(display, cm)
			x.sync(display, 0)
		})
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v", "-test.timeout=60s")
		cmd.Env = append(os.Environ(), composited+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("under a compositing manager: %v\n%s", err, out)
		}
		if bytes.Contains(out, []byte("--- SKIP")) {
			t.Skipf("under a compositing manager:\n%s", out)
		}
		return
	}

	var (
		scope    *core.Scope
		menuSize *core.Signal[core.Size]
		material *core.Signal[core.BackdropMaterial]
		ready    = make(chan struct{})
	)
	app := func(cx *core.Scope) core.Node {
		scope = cx
		menuSize = core.NewSignal(cx, core.Size{Width: 120, Height: 150})
		material = core.NewSignal(cx, core.BackdropRegular)
		close(ready)
		var trigger core.Ref
		return core.View{
			Style: core.Style{Width: core.Pt(300), Height: core.Pt(200), Background: driver.RGB(0xffffff)},
			Children: []core.Node{
				core.View{
					Ref: &trigger,
					Style: core.Style{
						Position: core.Absolute, Left: core.Pt(20), Top: core.Pt(150),
						Width: core.Pt(80), Height: core.Pt(30), Background: driver.RGB(0xcccccc),
					},
				},
				core.Overlay{
					Anchor:    &trigger,
					Placement: core.PlaceBottom,
					Align:     core.AlignStart,
					TestID:    "material-menu",
					StyleFunc: func() core.Style {
						sz := menuSize.Get()
						return core.Style{
							Width:            core.Pt(sz.Width),
							Height:           core.Pt(sz.Height),
							CornerRadius:     12,
							Background:       driver.RGBA(0xffffff, 0.45),
							BackdropFilters:  []core.Filter{core.Blur(24)},
							BackdropMaterial: material.Get(),
						}
					},
				},
			},
		}
	}

	w := startTestWindow(t, app, Options{Title: "nsgo-x11-popup-blur", Width: 300, Height: 200})
	<-ready

	var isX11 bool
	w.onLoop(t, func() { isX11 = displayServer() == "x11" })
	if !isX11 {
		t.Skip("runs on X11 display backend")
	}

	supportedAtom := atom("_NET_SUPPORTED")
	currentAtom := atom("_NET_CURRENT_DESKTOP")
	blurAtom := atom(x11AtomNameKDEBlurBehindRegion)

	readPopupMaterials := func() bool {
		ch := make(chan bool, 1)
		scope.Post(func() { ch <- scope.Env().PopupMaterials() })
		return <-ch
	}

	// 1. A compositing manager alone: PopupMaterials must be false.
	if readPopupMaterials() {
		t.Fatal("PopupMaterials is true without a window manager")
	}

	// Stand in as an EWMH window manager.
	wmWin := x.createWindow(display, root, 0, 0, 1, 1, 0, 0, 0)
	var hasRGBA bool
	w.onLoop(t, func() {
		bindLook()
		hasRGBA = gdkDisplayIsRGBA(gdkDisplayGetDefault()) != 0
	})
	if !hasRGBA {
		x.destroyWindow(display, wmWin)
		x.sync(display, 0)
		t.Skip("X11 display has no RGBA visual")
	}

	t.Cleanup(func() {
		for _, prop := range []uintptr{checkAtom, supportedAtom, currentAtom} {
			x.deleteProperty(display, root, prop)
		}
		x.destroyWindow(display, wmWin)
		x.sync(display, 0)
	})

	setWMHints := func(withBlur bool) {
		id := int(wmWin)
		for _, target := range []uintptr{root, wmWin} {
			x.changeProperty(display, target, checkAtom, desktopXAWindow, 32, desktopPropModeReplace, &id, 1)
		}
		hints := []int{int(currentAtom)}
		if withBlur {
			hints = append(hints, int(blurAtom))
		}
		x.changeProperty(display, root, supportedAtom, desktopXAAtom, 32, desktopPropModeReplace, &hints[0], int32(len(hints)))
		desk := 0
		x.changeProperty(display, root, currentAtom, desktopXACardinal, 32, desktopPropModeReplace, &desk, 1)
		x.sync(display, 0)
	}

	// 2. Composited X11 WITHOUT _KDE_NET_WM_BLUR_BEHIND_REGION: popover opens,
	// PopupMaterials stays false, and no blur property is set on the popup XID.
	setWMHints(false)
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(15 * time.Millisecond) {
		var ok bool
		w.onLoop(t, func() {
			w.updateEnvironment()
			w.syncPopups()
			ok = displayComposites() && len(w.overlayPopups) == 1 && w.overlayPopups[0].toldSet
		})
		if ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("composited X11 did not open the overlay popover")
		}
	}
	if readPopupMaterials() {
		t.Fatal("PopupMaterials is true without _KDE_NET_WM_BLUR_BEHIND_REGION in _NET_SUPPORTED")
	}

	readBlurRectsOnPopup := func() (xid uintptr, rects []popupBlurRect, selfBlurred bool) {
		var scale int32
		w.onLoop(t, func() {
			if len(w.overlayPopups) != 1 {
				return
			}
			p := w.overlayPopups[0]
			selfBlurred = w.backdrops[p.v] != 0
			if native := gtkWidgetGetNative(p.popover); native != 0 {
				bindX11Panels()
				if surf := gtkNativeGetSurface(native); surf != 0 && x11PanelsReady {
					xid = gdkX11SurfaceGetXID(surf)
				}
			}
			scale = max(gtkWidgetGetScaleFactor(p.popover), 1)
		})
		_ = scale
		if xid == 0 {
			return 0, nil, selfBlurred
		}
		x.sync(display, 0)
		var propType uintptr
		var propFmt int32
		var count, rem uint
		var propData *byte
		if x.getProperty(display, xid, blurAtom, 0, 1024, 0, desktopXACardinal, &propType, &propFmt, &count, &rem, &propData) != 0 || propData == nil {
			return xid, nil, selfBlurred
		}
		defer x.free(propData)
		if propType != desktopXACardinal || propFmt != 32 || count == 0 || count%4 != 0 {
			return xid, nil, selfBlurred
		}
		rawBytes := make([]byte, int(count)*x11SizeOfLong)
		copy(rawBytes, unsafe.Slice(propData, len(rawBytes)))
		for i := 0; i < int(count); i += 4 {
			u := func(idx int) int32 {
				return int32(uint32(binary.NativeEndian.Uint64(rawBytes[idx*x11SizeOfLong:])))
			}
			rects = append(rects, popupBlurRect{X: u(i), Y: u(i + 1), Width: u(i + 2), Height: u(i + 3)})
		}
		return xid, rects, selfBlurred
	}

	if xid, rects, selfBlurred := readBlurRectsOnPopup(); xid == 0 || len(rects) != 0 || selfBlurred {
		t.Fatalf("without blur atom: xid=%#x rects=%+v selfBlurred=%v, want non-zero xid, no blur rects, and no main-window self-blur", xid, rects, selfBlurred)
	}

	// 3. Advertise _KDE_NET_WM_BLUR_BEHIND_REGION in _NET_SUPPORTED:
	// PopupMaterials becomes true and the popover's XID receives the rounded blur region.
	// Reset the WM check window briefly so GDK refreshes its cached _NET_SUPPORTED list.
	x.deleteProperty(display, root, checkAtom)
	x.destroyWindow(display, wmWin)
	x.sync(display, 0)
	wmWin = x.createWindow(display, root, 0, 0, 1, 1, 0, 0, 0)
	setWMHints(true)
	w.onLoop(t, func() {
		for gMainContextIteration(0, 0) != 0 {
		}
		w.updateEnvironment()
		for _, p := range w.overlayPopups {
			p.syncBackdropBlur()
		}
	})
	if !readPopupMaterials() {
		t.Fatal("PopupMaterials stayed false with composited _KDE_NET_WM_BLUR_BEHIND_REGION")
	}

	waitForBlurBounds := func(wantW, wantH int32) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(15 * time.Millisecond) {
			var scale int32 = 1
			w.onLoop(t, func() {
				if len(w.overlayPopups) == 1 {
					scale = max(gtkWidgetGetScaleFactor(w.overlayPopups[0].popover), 1)
				}
			})
			_, rects, selfBlurred := readBlurRectsOnPopup()
			if len(rects) > 0 && !selfBlurred {
				minX, minY := rects[0].X, rects[0].Y
				maxX, maxY := rects[0].X+rects[0].Width, rects[0].Y+rects[0].Height
				for _, r := range rects {
					minX, minY = min(minX, r.X), min(minY, r.Y)
					maxX, maxY = max(maxX, r.X+r.Width), max(maxY, r.Y+r.Height)
				}
				if maxX-minX == wantW*scale && maxY-minY == wantH*scale && rects[0].X > minX {
					return
				}
			}
			if time.Now().After(deadline) {
				t.Fatalf("timed out waiting for %dx%d rounded blur region: rects=%+v selfBlurred=%v", wantW, wantH, rects, selfBlurred)
			}
		}
	}

	waitForBlurBounds(120, 150)

	// 4. Resize the material overlay -> X11 blur region updates to 180x200.
	scope.Post(func() { menuSize.Set(core.Size{Width: 180, Height: 200}) })
	waitForBlurBounds(180, 200)

	// 5. Switch material to BackdropUltraThin -> _KDE_NET_WM_BLUR_BEHIND_REGION is deleted.
	scope.Post(func() { material.Set(core.BackdropUltraThin) })
	for deadline := time.Now().Add(3 * time.Second); ; time.Sleep(15 * time.Millisecond) {
		if _, rects, _ := readBlurRectsOnPopup(); len(rects) == 0 {
			break
		}
		if time.Now().After(deadline) {
			_, rects, _ := readBlurRectsOnPopup()
			t.Fatalf("BackdropUltraThin did not delete _KDE_NET_WM_BLUR_BEHIND_REGION: %+v", rects)
		}
	}

	// 6. Switch material to BackdropThin -> _KDE_NET_WM_BLUR_BEHIND_REGION returns.
	scope.Post(func() { material.Set(core.BackdropThin) })
	waitForBlurBounds(180, 200)
}
