package webhistory_test

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// TestMissingEngineShowsAPlaceholder mounts web views on an Android device whose WebView provider is disabled, which only the caller can do, so it runs by hand (#5731):
//
//	adb shell pm disable-user --user 0 com.google.android.webview
//	go tool nsgo test -target android -env NSGO_TEST_WEB_ENGINE=missing -run TestMissingEngine ./internal/testhost/testdata/webhistory
//	adb shell pm enable com.google.android.webview
func TestMissingEngineShowsAPlaceholder(t *testing.T) {
	if os.Getenv("NSGO_TEST_WEB_ENGINE") != "missing" {
		t.Skip("needs a device whose WebView provider is disabled")
	}
	var second *core.Signal[bool]
	var source *core.Signal[core.WebSource]
	page := &historyPage{}
	failed := func(err error) {
		page.mu.Lock()
		defer page.mu.Unlock()
		page.errors = append(page.errors, err)
	}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		page.scope = cx
		second, source = core.NewSignal(cx, false), core.NewSignal(cx, core.WebSrc("https://example.com/first"))
		style := core.Style{Width: core.Pt(260), Height: core.Pt(180)}
		return core.View{Children: []core.Node{
			core.WebView{Ref: &page.ref, SourceFunc: source.Get, TestID: "web", Style: style, OnError: failed},
			core.Show{When: second.Get, Then: func(*core.Scope) core.Node {
				return core.WebView{Source: core.WebSrc("https://example.com/second"), Style: style, OnError: failed}
			}},
			core.Text{Content: "alive"},
		}}
	}, nsgotest.Size(280, 400))
	reported := func(urls ...string) {
		t.Helper()
		app.WaitUntil(15*time.Second, func() bool {
			page.mu.Lock()
			defer page.mu.Unlock()
			return len(page.errors) >= len(urls)
		})
		time.Sleep(500 * time.Millisecond) // for an error too many
		page.mu.Lock()
		defer page.mu.Unlock()
		if len(page.errors) != len(urls) {
			t.Fatalf("OnError heard %d errors, want %d: %v", len(page.errors), len(urls), page.errors)
		}
		for i, err := range page.errors {
			var web *core.WebError
			if !errors.Is(err, core.ErrWebEngineMissing) || !errors.As(err, &web) || web.URL != urls[i] {
				t.Errorf("error %d = %v, want core.ErrWebEngineMissing for %s", i, err, urls[i])
			}
			t.Log(err)
		}
	}
	reported("https://example.com/first")
	app.Find("alive")

	// What the view is told next finds no page and is no error.
	page.scope.Post(func() {
		page.ref.Reload()
		page.ref.GoBack()
		page.ref.GoForward()
		page.ref.StopLoading()
		page.ref.Load(core.WebSrc("https://example.com/loaded"))
		page.ref.Evaluate("1", func(string, error) {})
		source.Set(core.WebSrc("https://example.com/changed"))
	})
	app.Settle()
	reported("https://example.com/first")

	page.scope.Post(func() { second.Set(true) })
	reported("https://example.com/first", "https://example.com/second")
	page.scope.Post(func() { second.Set(false) })
	app.Settle()
	app.Find("alive")
}
