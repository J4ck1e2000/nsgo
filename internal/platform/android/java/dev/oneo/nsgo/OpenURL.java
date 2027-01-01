package dev.oneo.nsgo;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.net.Uri;

/**
 * Chooses how Services.openURL opens a link: an http or https link that
 * Android resolves back to this app, such as its verified app links, opens
 * in the browser, as on iOS, while other links open the app that handles
 * them, including this app for its url_schemes.
 */
final class OpenURL {
    private OpenURL() {}

    /** Returns the intent that opens url. */
    static Intent activityIntent(Context context, String url) {
        Uri uri = Uri.parse(url);
        Intent intent = new Intent(Intent.ACTION_VIEW, uri);
        String scheme = uri.getScheme();
        if (("http".equalsIgnoreCase(scheme) || "https".equalsIgnoreCase(scheme))
                && resolvesToOwnApp(context, intent)) {
            intent = Intent.makeMainSelectorActivity(Intent.ACTION_MAIN, Intent.CATEGORY_APP_BROWSER);
            intent.setData(uri);
        }
        if (!(context instanceof Activity)) intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
        return intent;
    }

    /** Whether view resolves to this app's package. */
    private static boolean resolvesToOwnApp(Context context, Intent view) {
        ResolveInfo handler;
        try {
            PackageManager pm = context.getPackageManager();
            handler = pm == null ? null : pm.resolveActivity(view, PackageManager.MATCH_DEFAULT_ONLY);
        } catch (RuntimeException ignored) {
            return false;
        }
        return handler != null && handler.activityInfo != null
                && context.getPackageName().equals(handler.activityInfo.packageName);
    }

    /** Opens url in the browser or the app that handles it; false when none does. */
    static boolean open(Context context, String url) {
        Intent intent = activityIntent(context, url);
        try {
            context.startActivity(intent);
            return true;
        } catch (ActivityNotFoundException | SecurityException e) {
            return false;
        }
    }
}
