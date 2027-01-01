package android

import "testing"

// Exercise the runtime's WebChromeClient with delayed system answers, including
// changes while the permission dialog is open. The JVM fixture supplies only
// Android's request and callback types; the capture policy is runtime source.
func TestWebMediaPermissionLifetime(t *testing.T) {
	runJavaAlgorithm(t, "webmedia", "WebMediaCheck", nil, "WebMedia", "WebFiles", "FileTypes")
}

// TestWebFileInputsAnswerOnceJava runs a page's file inputs through WebMedia.java and WebFiles.java on the JVM: WebFilesCheck asserts what the picker offers and that each input is answered exactly once, whether the user chooses or cancels, nothing can pick, the page leaves, the view closes, another input opens a picker or the host passes no results on (#5712).
func TestWebFileInputsAnswerOnceJava(t *testing.T) {
	runJavaAlgorithm(t, "webmedia", "WebFilesCheck", nil, "WebMedia", "WebFiles", "FileTypes")
}
