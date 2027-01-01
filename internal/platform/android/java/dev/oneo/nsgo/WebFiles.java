package dev.oneo.nsgo;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ProviderInfo;
import android.net.Uri;
import android.webkit.MimeTypeMap;
import android.webkit.WebChromeClient.FileChooserParams;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;

/**
 * The system's picker for the file inputs of a view's web pages, one at a time, whose answer the activity hears. UI thread.
 *
 * An embedding host's activity passes its results to NsgoView.activityResult only if the host wrote that. A picker it does not would leave the page's input waiting for good, so a page there hears that nothing was chosen: at once when no code of the host's hears results, as the activity's class tells, and else when the window's focus comes back without one. The focus only suggests it, as it may come back while the picker still shows, in split screen say, so that ends one input and the next opens the picker again.
 */
final class WebFiles {
    static final int REQUEST = 0x6e82;

    /** The page waiting for the picker that shows, or null. */
    private Consumer<Uri[]> waiting;
    private boolean multiple;
    /** Whether the picker that shows has taken the window's focus. */
    private boolean covered;
    /** Whether the activity is known to pass its results here, as NSGo's own does and one that has. */
    private boolean forwarded;

    /** Opens the picker for a page and answers with the files chosen, or null for none, which the page a new picker replaces gets too. */
    void choose(Activity activity, FileChooserParams params, Consumer<Uri[]> answer) {
        answer(null);
        if (activity == null || !hearsResults(activity.getClass())) {
            answer.accept(null);
            return;
        }
        if (activity instanceof NsgoActivity) forwarded = true;
        multiple = params.getMode() == FileChooserParams.MODE_OPEN_MULTIPLE;
        covered = false;
        waiting = answer;
        try {
            activity.startActivityForResult(intent(params), REQUEST);
        } catch (ActivityNotFoundException | SecurityException e) {
            answer(null);
        }
    }

    /** Hears the picker's result, which goes to no page when the one that asked has left. */
    void result(Context context, int result, Intent data) {
        forwarded = true;
        answer(result == Activity.RESULT_OK ? chosen(context, data) : null);
    }

    /** Hears the window's focus. A result arrives before the activity resumes, so focus that comes back without one most likely came from a picker whose result the host did not pass on. */
    void focusChanged(boolean focused) {
        if (waiting == null || forwarded) return;
        if (!focused) {
            covered = true;
        } else if (covered) {
            answer(null);
        }
    }

    private void answer(Uri[] files) {
        Consumer<Uri[]> page = waiting;
        waiting = null;
        if (page != null) page.accept(files);
    }

    /** Whether an activity of this class has code of its own that hears results, rather than Android's or AndroidX's alone. */
    private static boolean hearsResults(Class<?> activity) {
        for (Class<?> c = activity; c != null; c = c.getSuperclass()) {
            if (c.getName().startsWith("android.") || c.getName().startsWith("androidx.")) return false;
            try {
                c.getDeclaredMethod("onActivityResult", int.class, int.class, Intent.class);
                return true;
            } catch (NoSuchMethodException inherited) {
                // Its superclass may have one.
            }
        }
        return false;
    }

    /** The engine's own intent, with the types accept names, which it takes as they are written and only the first of, and several files where the input takes them. */
    private Intent intent(FileChooserParams params) {
        Intent intent = params.createIntent();
        MimeTypeMap map = MimeTypeMap.getSingleton();
        String[] types = FileTypes.accepted(params.getAcceptTypes(), map::getMimeTypeFromExtension, map::getExtensionFromMimeType);
        intent.setType(types.length == 1 ? types[0] : "*/*");
        if (types.length > 1) intent.putExtra(Intent.EXTRA_MIME_TYPES, types);
        intent.putExtra(Intent.EXTRA_ALLOW_MULTIPLE, multiple);
        return intent;
    }

    /** The files a picker answered with, or null for none. Any app may offer itself as the picker, so what it names must not make this app read its own private files to the page: only content: URIs, and none of the app's providers that other apps cannot reach. */
    private Uri[] chosen(Context context, Intent data) {
        List<Uri> uris = new ArrayList<>();
        ClipData clip = data == null ? null : data.getClipData();
        if (clip != null) {
            for (int i = 0; i < clip.getItemCount(); i++) add(context, uris, clip.getItemAt(i).getUri());
        } else if (data != null) {
            add(context, uris, data.getData());
        }
        if (uris.isEmpty()) return null;
        return (multiple ? uris : uris.subList(0, 1)).toArray(new Uri[0]);
    }

    private static void add(Context context, List<Uri> uris, Uri uri) {
        if (uri == null || !"content".equals(uri.getScheme()) || uri.getAuthority() == null) return;
        // A URI may name the user its provider runs for before an @.
        String authority = uri.getAuthority().substring(uri.getAuthority().lastIndexOf('@') + 1);
        PackageManager packages = context.getPackageManager();
        ProviderInfo provider = packages.resolveContentProvider(authority, 0);
        if (provider != null && !provider.exported && context.getPackageName().equals(provider.packageName)) return;
        uris.add(uri);
    }
}
