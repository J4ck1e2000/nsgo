package syswait

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

func TestWithinHandsOnWhatComesLate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var late []int
		call := func(took time.Duration) (int, error) {
			return Within("the service", time.Second, nil, func() (int, error) {
				time.Sleep(took)
				return int(took / time.Millisecond), nil
			}, func(n int, _ error) { late = append(late, n) })
		}
		if n, err := call(999 * time.Millisecond); n != 999 || err != nil {
			t.Fatalf("an answer in time = %v, %v", n, err)
		}
		start := time.Now()
		if n, err := call(3 * time.Second); n != 0 || !errors.Is(err, ErrNoAnswer) || time.Since(start) != time.Second {
			t.Fatalf("a late answer = %v, %v after %v", n, err, time.Since(start))
		}
		// The first still hangs.
		if n, err := call(time.Millisecond); n != 1 || err != nil {
			t.Fatalf("a call beside a late one = %v, %v", n, err)
		}
		time.Sleep(3 * time.Second)
		if !slices.Equal(late, []int{3000}) {
			t.Fatalf("late took %v, want 3000 once", late)
		}
		quitting := make(chan struct{})
		close(quitting)
		if _, err := Within("the service", time.Second, quitting, func() (int, error) { time.Sleep(time.Second); return 0, nil }, func(int, error) {}); !errors.Is(err, ErrQuitting) {
			t.Fatalf("quitting = %v", err)
		}
		time.Sleep(time.Second)
	})
}

func TestListKeepsTheLastAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var took time.Duration
		var answer []string
		var fail error
		l := &List[string]{What: "the server", Limit: time.Second, Query: func() ([]string, error) {
			list, err := answer, fail
			time.Sleep(took)
			return list, err
		}}
		changed := 0
		get := func(want []string, wait time.Duration, late bool) {
			t.Helper()
			start := time.Now()
			got, err := l.Get(nil, "app", func() { changed++ })
			if !slices.Equal(got, want) || errors.Is(err, ErrNoAnswer) != late || time.Since(start) != wait {
				t.Fatalf("Get = %v, %v after %v, want %v after %v, late %v", got, err, time.Since(start), want, wait, late)
			}
		}
		took, answer = 2*time.Second, []string{"a"}
		get(nil, time.Second, true)
		get(nil, 0, true)
		time.Sleep(2 * time.Second)
		if changed != 1 {
			t.Fatalf("changed ran %d times, want 1", changed)
		}
		took, answer = 0, []string{"a", "b"}
		get([]string{"a", "b"}, 0, false)

		// One that fails late changes nothing.
		took, fail = 2*time.Second, errors.New("gone")
		get([]string{"a", "b"}, time.Second, true)
		time.Sleep(2 * time.Second)
		if changed != 1 {
			t.Fatalf("a late failure ran changed")
		}
		// One that fails in time is an empty list, and the next call asks again.
		took = 0
		get(nil, 0, false)
		fail = nil
		get([]string{"a", "b"}, 0, false)
	})
}

func TestQuittingFollowsTheLastApp(t *testing.T) {
	closed := func(c <-chan struct{}) bool {
		select {
		case <-c:
			return true
		default:
			return false
		}
	}
	before := Quitting()
	a, b := StartApp(), StartApp()
	a.Stop()
	if closed(Quitting()) {
		t.Fatal("closed while an app runs")
	}
	b.Stop()
	b.Stop()
	if !closed(before) || !closed(Quitting()) {
		t.Fatal("open though every app ends")
	}
	b.Exit()
	if !closed(Quitting()) {
		t.Fatal("open though an app still ends")
	}
	a.Exit()
	if closed(Quitting()) {
		t.Fatal("closed after the apps ended")
	}
	var none *App
	none.Stop()
	none.Exit()
}
