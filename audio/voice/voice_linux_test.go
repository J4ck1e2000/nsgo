//go:build linux && !android && !nsgotui && !nsgoandroidhost

package voice

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestGstWebRTCRate(t *testing.T) {
	cases := []struct {
		in, want int
	}{
		{48000, 48000},
		{44100, 48000},
		{32000, 32000},
		{24000, 32000},
		{16000, 16000},
		{8000, 8000},
	}
	for _, tc := range cases {
		if got := gstWebRTCRate(tc.in); got != tc.want {
			t.Errorf("gstWebRTCRate(%d) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestGstVoicePipelineDesc(t *testing.T) {
	cfg, err := normalizeConfig(Config{SampleRate: 44100, Channels: 1})
	if err != nil {
		t.Fatalf("normalizeConfig: %v", err)
	}
	desc := gstVoicePipelineDesc(cfg, true)
	wantDSP := "audio/x-raw,format=S16LE,layout=interleaved,rate=48000,channels=1"
	if strings.Count(desc, wantDSP) != 2 {
		t.Fatalf("expected matching DSP caps %q before both probe and webrtcdsp, got:\n%s", wantDSP, desc)
	}
	for _, want := range []string{
		"pulsesrc buffer-time=40000 latency-time=10000",
		"pulsesink buffer-time=40000 latency-time=10000",
		"noise-suppression-level=high",
		"echo-cancel=true",
		"noise-suppression=true",
		"gain-control=true",
	} {
		if !strings.Contains(desc, want) {
			t.Errorf("pipeline missing %q:\n%s", want, desc)
		}
	}

	fallback := gstVoicePipelineDesc(cfg, false)
	if !strings.Contains(fallback, "autoaudiosrc") || !strings.Contains(fallback, "autoaudiosink") {
		t.Errorf("expected autoaudiosrc/autoaudiosink fallback when hasPulse=false:\n%s", fallback)
	}

	if loadGstVoice() && gstVoice.hasWebRTC3A {
		var gerr uintptr
		pipe := gstVoice.parseLaunch(cstr(gstVoicePipelineDesc(cfg, gstVoice.hasPulse)), &gerr)
		if gerr != 0 {
			gstVoice.errorFree(gerr)
			if pipe != 0 {
				gstVoice.objectUnref(pipe)
			}
			t.Fatalf("gst_parse_launch failed for generated pipeline")
		}
		if pipe == 0 {
			t.Fatal("gst_parse_launch returned nil pipeline")
		}
		gstVoice.objectUnref(pipe)
	}
}

func TestWrapPulseMainloopLockPinsOSThread(t *testing.T) {
	var mu sync.Mutex
	var ownerTID int
	lock, unlock := wrapPulseMainloopLock(
		func(ml uintptr) {
			if ml != 0x42 {
				t.Errorf("lock ml = %#x, want 0x42", ml)
			}
			mu.Lock()
			ownerTID = syscall.Gettid()
		},
		func(ml uintptr) {
			if ml != 0x42 {
				t.Errorf("unlock ml = %#x, want 0x42", ml)
			}
			if got := syscall.Gettid(); got != ownerTID {
				t.Errorf("rawUnlock ran on TID %d, want lock owner TID %d", got, ownerTID)
			}
			ownerTID = 0
			mu.Unlock()
		},
	)

	stopChurn := make(chan struct{})
	var churnWG sync.WaitGroup
	for range 4 {
		churnWG.Go(func() {
			for {
				select {
				case <-stopChurn:
					return
				default:
					runtime.LockOSThread()
					runtime.Gosched()
					runtime.UnlockOSThread()
				}
			}
		})
	}
	defer func() {
		close(stopChurn)
		churnWG.Wait()
	}()

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 16 {
				lock(0x42)
				runtime.Gosched()
				time.Sleep(100 * time.Microsecond)
				unlock(0x42)
			}
		})
	}
	wg.Wait()

	panicLock, _ := wrapPulseMainloopLock(
		func(uintptr) { panic("boom") },
		func(uintptr) {},
	)
	func() {
		defer func() {
			if r := recover(); r != "boom" {
				t.Fatalf("recover = %v, want boom", r)
			}
		}()
		panicLock(0x42)
	}()
}

// lateSession counts how often it is closed.
type lateSession struct {
	voiceBackend
	closed int
}

func (s *lateSession) Close() { s.closed++ }

func TestSessionThatOpensLateIsClosed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := &lateSession{}
		open := func(took time.Duration) (voiceBackend, error) {
			return openWithin(openWait, nil, func() (voiceBackend, error) {
				time.Sleep(took)
				return s, nil
			})
		}
		if got, err := open(openWait - time.Millisecond); got != s || err != nil || s.closed != 0 {
			t.Fatalf("a session in time = %v, %v, closed %d times", got, err, s.closed)
		}
		if got, err := open(openWait + time.Second); got != nil || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("a late session = %v, %v", got, err)
		}
		time.Sleep(2 * time.Second)
		if s.closed != 1 {
			t.Fatalf("the late session was closed %d times, want 1", s.closed)
		}
	})
}
