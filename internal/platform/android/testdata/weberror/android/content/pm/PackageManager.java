package android.content.pm;

public final class PackageManager {
    public static final int PERMISSION_GRANTED = 0;
    public static final String FEATURE_WEBVIEW = "android.software.webview";
    public static boolean hasWebView = true;

    public boolean hasSystemFeature(String name) {
        return !FEATURE_WEBVIEW.equals(name) || hasWebView;
    }
}
