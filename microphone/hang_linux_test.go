//go:build linux && !android

package microphone

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nsgo-dev/nsgo/internal/syswait"
)

func TestInputThatOpensLateIsClosedUnheard(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		heard, failed, stopped := 0, 0, 0
		open := func(took time.Duration) (*captureSession, error) {
			return openCaptureWithin(captureWait, nil, func([]int16) { heard++ }, func(error) { failed++ }, func(samples func([]int16), fail func(error)) (*captureSession, error) {
				time.Sleep(took)
				samples([]int16{1})
				fail(errors.New("lost"))
				return &captureSession{stop: func() { stopped++ }}, nil
			})
		}
		if s, err := open(captureWait - time.Millisecond); s == nil || err != nil || heard != 1 || failed != 1 {
			t.Fatalf("an input in time = %v, %v, heard %d and %d", s, err, heard, failed)
		}
		if s, err := open(captureWait + time.Second); s != nil || !errors.Is(err, ErrUnavailable) {
			t.Fatalf("a late input = %v, %v", s, err)
		}
		time.Sleep(2 * time.Second)
		if heard != 1 || failed != 1 || stopped != 1 {
			t.Fatalf("a late input was heard %d and %d times and stopped %d times, want 1, 1 and 1", heard, failed, stopped)
		}
	})
}

// TestInputsOfAHangingServer lists and opens inputs of a PulseAudio server that accepts connections and never answers.
func TestInputsOfAHangingServer(t *testing.T) {
	if !loadPulseDeviceOps() {
		t.Skip("no PulseAudio client library")
	}
	dir, err := os.MkdirTemp("", "nsgo-pulse") // t.TempDir's path can be too long for a socket.
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	l, err := net.Listen("unix", filepath.Join(dir, "native"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PULSE_SERVER", "unix:"+l.Addr().String())
	inputs, limit := pulseInputs, 200*time.Millisecond
	pulseInputs = &syswait.List[Device]{What: inputs.What, Limit: limit, Query: pulseSources}
	defer func() { pulseInputs = inputs }()
	start := time.Now()
	for range 2 {
		if d := systemDevices(); len(d) != 0 {
			t.Errorf("devices = %v", d)
		}
	}
	_, err = openCaptureWithin(limit, nil, func([]int16) {}, nil, func(samples func([]int16), fail func(error)) (*captureSession, error) {
		return tryLinuxCapture("", 48000, 1, true, samples, nil, fail)
	})
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("opening = %v, want ErrUnavailable", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("the calls took %v", d)
	}
	l.Close() // Its waiting connections end, and with them the calls left behind.
}
