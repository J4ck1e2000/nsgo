// Package syswait bounds the waits for system services that can hang, such as Linux's sound server, on goroutines the app needs, its engine's first.
package syswait

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
)

var (
	// ErrNoAnswer ends a wait that reached its limit.
	ErrNoAnswer = errors.New("did not answer")
	// ErrQuitting ends a wait the app did not stay for.
	ErrQuitting = errors.New("had no time to answer, as the app is quitting")
)

// Within returns what call does, or an error naming what once limit has passed or quitting closes. late then takes what call returns after all, to release it.
//
// call has a goroutine of its own, as system libraries can hang in it for good. One stuck there keeps its goroutine, and later calls run on their own.
func Within[T any](what string, limit time.Duration, quitting <-chan struct{}, call func() (T, error), late func(T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	returned, abandoned := make(chan result), make(chan struct{})
	go func() {
		value, err := call()
		select {
		case returned <- result{value, err}:
		case <-abandoned:
			late(value, err)
		}
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	var none T
	select {
	case r := <-returned:
		return r.value, r.err
	case <-timer.C:
		close(abandoned)
		return none, fmt.Errorf("%s %w", what, ErrNoAnswer)
	case <-quitting:
		close(abandoned)
		return none, fmt.Errorf("%s %w", what, ErrQuitting)
	}
}

// List asks a service for a list and keeps the last answer for when it hangs.
type List[T any] struct {
	// What names the service in errors.
	What string
	// Limit is how long Get waits for Query.
	Limit time.Duration
	// Query asks for the list; an error counts as an empty one.
	Query func() ([]T, error)

	mu      sync.Mutex
	last    []T
	late    int // queries that outlasted their wait and still run
	waiting map[any]func()
}

// Get returns the list, or the last one and an error when the service does not answer in time. While a query is late, Get returns that at once rather than wait again; changed then runs, on another goroutine and once for each key, as soon as a late query brings a list.
func (l *List[T]) Get(quitting <-chan struct{}, key any, changed func()) ([]T, error) {
	l.mu.Lock()
	if l.late > 0 {
		defer l.mu.Unlock()
		l.wait(key, changed)
		return slices.Clone(l.last), fmt.Errorf("%s %w", l.What, ErrNoAnswer)
	}
	l.mu.Unlock()
	noted := make(chan struct{}) // closed once Get counted the query as late
	var failed error
	list, err := Within(l.What, l.Limit, quitting, func() (list []T, _ error) {
		list, failed = l.Query()
		return list, nil
	}, func(list []T, _ error) {
		<-noted
		l.answered(list, failed)
	})
	l.mu.Lock()
	defer l.mu.Unlock()
	if err != nil {
		l.late++
		l.wait(key, changed)
		close(noted)
		return slices.Clone(l.last), err
	}
	if failed != nil {
		list = nil
	}
	l.last = list
	return slices.Clone(list), nil
}

// answered takes what a late query returned.
func (l *List[T]) answered(list []T, err error) {
	l.mu.Lock()
	l.late--
	var changed []func()
	if err == nil {
		l.last = list
		for _, fn := range l.waiting {
			changed = append(changed, fn)
		}
		clear(l.waiting)
	}
	l.mu.Unlock()
	for _, fn := range changed {
		fn()
	}
}

func (l *List[T]) wait(key any, changed func()) {
	if l.waiting == nil {
		l.waiting = map[any]func(){}
	}
	l.waiting[key] = changed
}
