package android

import (
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenURLBrowserForOwnLinksJava runs OpenURL.java on the JVM with Android
// stubs: the app's own verified http and https links open a browser selector
// with the URL, while other apps' links and the app's own url_schemes stay
// ACTION_VIEW.
func TestOpenURLBrowserForOwnLinksJava(t *testing.T) {
	javac, java := androidJDK(t)
	classes := t.TempDir()
	args := []string{"-d", classes, "java/dev/oneo/nsgo/OpenURL.java"}
	if err := filepath.WalkDir("testdata/openurl", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".java") {
			args = append(args, path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.CommandContext(t.Context(), javac, args...).CombinedOutput(); err != nil {
		t.Fatalf("javac: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), java, "-cp", classes, "dev.oneo.nsgo.OpenURLCheck").CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "ok" {
		t.Fatalf("java: %v\n%s", err, out)
	}
}
