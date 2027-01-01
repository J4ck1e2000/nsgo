package syswait

import "sync"

var apps struct {
	mu              sync.Mutex
	running, ending int
	closed          bool
	quitting        chan struct{}
}

// Quitting is closed while the process's apps end: once the last one running is to end, until it has. It is for the packages that know no app, such as microphone; one that knows its engine uses the engine's Stopping. A process that runs no app never closes it.
func Quitting() <-chan struct{} {
	apps.mu.Lock()
	defer apps.mu.Unlock()
	renewQuitting(false)
	return apps.quitting
}

func renewQuitting(ended bool) {
	if apps.quitting == nil || ended && apps.closed {
		apps.quitting, apps.closed = make(chan struct{}), false
	}
}

// App is a running app's part in Quitting. A nil App has none.
type App struct{ stopped, exited bool }

// StartApp counts an app as running.
func StartApp() *App {
	apps.mu.Lock()
	defer apps.mu.Unlock()
	apps.running++
	renewQuitting(true)
	return &App{}
}

// Stop says the app is to end.
func (a *App) Stop() {
	if a == nil {
		return
	}
	apps.mu.Lock()
	defer apps.mu.Unlock()
	a.stop()
}

func (a *App) stop() {
	if a.stopped {
		return
	}
	a.stopped = true
	apps.running--
	apps.ending++
	if apps.running == 0 && !apps.closed {
		renewQuitting(false)
		apps.closed = true
		close(apps.quitting)
	}
}

// Exit says the app has ended.
func (a *App) Exit() {
	if a == nil {
		return
	}
	apps.mu.Lock()
	defer apps.mu.Unlock()
	if a.exited {
		return
	}
	a.stop()
	a.exited = true
	if apps.ending--; apps.ending == 0 {
		renewQuitting(true)
	}
}
