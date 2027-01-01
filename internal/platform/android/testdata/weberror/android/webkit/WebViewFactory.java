package android.webkit;

public final class WebViewFactory {
    /** What WebView's constructor throws without a usable provider, wrapped as the framework wraps it. */
    public static RuntimeException missing(String why) {
        return new RuntimeException(new RuntimeException(new MissingWebViewPackageException(why)));
    }

    static class MissingWebViewPackageException extends Exception {
        MissingWebViewPackageException(String message) {
            super(message);
        }
    }
}
