package nsgotest

import "testing"

// atCleanup runs f when t ends, and lets go of it then. The testing package keeps the functions a finished parallel subtest gave to Cleanup until its parent ends, so an app they lead to would stay in memory with those of all its siblings.
func atCleanup(t testing.TB, f func()) {
	t.Helper()
	t.Cleanup(func() {
		run := f
		f = nil
		run()
	})
}
