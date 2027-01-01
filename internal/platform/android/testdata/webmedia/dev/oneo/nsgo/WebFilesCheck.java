package dev.oneo.nsgo;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.ClipData;
import android.content.Intent;
import android.net.Uri;
import android.webkit.ValueCallback;
import android.webkit.WebChromeClient.FileChooserParams;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

/** Has a page's file inputs open WebFiles's picker through WebMedia, as a web view does, and checks that each input is answered exactly once however the picker, the page or the host ends it, and opens a picker again afterwards. */
public final class WebFilesCheck {
    /** An activity that hears results, as NsgoActivity and a host that passes them on do. */
    private static class Host extends Activity {
        @Override
        protected void onActivityResult(int request, int result, Intent data) {}
    }

    /** One whose superclass hears them. */
    private static final class SubHost extends Host {}

    /** One that hears none. */
    private static final class Deaf extends Activity {}

    private static final class Input implements ValueCallback<Uri[]> {
        final List<Uri[]> answers = new ArrayList<>();

        @Override
        public void onReceiveValue(Uri[] files) {
            answers.add(files);
        }

        void waits(String when) {
            check(answers.isEmpty(), when + ": answered while the picker shows");
        }

        /** Checks the one answer: the files named, or null for none. */
        void answered(String when, String... files) {
            check(answers.size() == 1, when + ": answered " + answers.size() + " times");
            String got = answers.get(0) == null ? "null" : Arrays.toString(answers.get(0));
            check(got.equals(files.length == 0 ? "null" : Arrays.toString(files)), when + ": answered " + got);
        }
    }

    private static final class Page {
        final WebMedia media;

        Page(WebFiles files, Activity activity) {
            media = new WebMedia(p -> false, (p, answer) -> answer.accept(false), (params, answer) -> files.choose(activity, params, answer));
        }

        Input open(int mode, String... accept) {
            Input input = new Input();
            check(media.onShowFileChooser(null, input, new FileChooserParams() {
                @Override
                public int getMode() {
                    return mode;
                }

                @Override
                public String[] getAcceptTypes() {
                    return accept;
                }

                @Override
                public Intent createIntent() {
                    return new Intent();
                }
            }), "left the input to the engine, which then answers it too");
            return input;
        }

        Input open() {
            return open(FileChooserParams.MODE_OPEN);
        }
    }

    private static void check(boolean ok, String why) {
        if (!ok) throw new AssertionError(why);
    }

    private static Intent picked(String... uris) {
        Intent data = new Intent();
        if (uris.length == 1) {
            data.data = Uri.parse(uris[0]);
        } else {
            data.clip = new ClipData(Arrays.stream(uris).map(Uri::parse).toList());
        }
        return data;
    }

    public static void main(String[] args) {
        String a = "content://other.files/a", b = "content://other.files/b";
        Activity host = new SubHost();
        WebFiles files = new WebFiles();
        Page page = new Page(files, host);

        // What the picker offers.
        Input input = page.open(FileChooserParams.MODE_OPEN, "image/*", ".PDF");
        Intent intent = host.started.get(0);
        check(intent.type.equals("*/*") && Arrays.equals(intent.types, new String[] {"image/*", "application/pdf"}) && !intent.multiple,
                "offered " + intent.type + " " + Arrays.toString(intent.types));
        input.waits("chosen");
        files.result(host, Activity.RESULT_OK, picked(a));
        files.result(host, Activity.RESULT_OK, picked(a));
        page.media.leave();
        input.answered("chosen", a);

        input = page.open(FileChooserParams.MODE_OPEN_MULTIPLE, "image/png");
        intent = host.started.get(1);
        check(intent.type.equals("image/png") && intent.types == null && intent.multiple, "offered " + intent.type + " for one type");
        files.result(host, Activity.RESULT_OK, picked(a, b));
        input.answered("several chosen", a, b);

        input = page.open();
        check(host.started.get(2).type.equals("*/*"), "an input without accept offers " + host.started.get(2).type);
        files.result(host, Activity.RESULT_OK, picked(a, b));
        input.answered("several for an input that takes one", a);

        // Canceled, or an answer that names nothing.
        input = page.open();
        files.result(host, Activity.RESULT_CANCELED, null);
        input.answered("canceled");
        input = page.open();
        files.result(host, Activity.RESULT_OK, null);
        input.answered("no data");

        // The app's own private files, which a picker may name but not read.
        input = page.open(FileChooserParams.MODE_OPEN_MULTIPLE);
        files.result(host, Activity.RESULT_OK, picked("file:///data/data/app.example/secret", "content://app.files/x", "content://0@app.files/x", "content://app.documents/x", a));
        input.answered("private files", "content://app.documents/x", a);
        input = page.open();
        files.result(host, Activity.RESULT_OK, picked("content://app.files/x"));
        input.answered("a private file alone");

        // No activity can pick.
        for (RuntimeException failure : new RuntimeException[] {new ActivityNotFoundException(), new SecurityException()}) {
            host.failure = failure;
            input = page.open();
            input.answered("no picker");
        }
        host.failure = null;

        // The page leaves, and its renderer process ends, which leave the same way; the picker then answers no one.
        input = page.open();
        page.media.leave();
        input.answered("left");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("left, then chosen");

        // A second input, of the page or of another web view, takes the picker.
        input = page.open();
        Input second = page.open();
        input.answered("replaced");
        second.waits("replacing");
        Page other = new Page(files, host);
        Input third = other.open();
        second.answered("replaced by another view");
        page.media.leave();
        third.waits("another view's page left");
        files.result(host, Activity.RESULT_OK, picked(b));
        third.answered("the last one", b);
        input.answered("replaced, then chosen");

        // The view closes.
        input = page.open();
        page.media.close();
        input.answered("closed");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("closed, then chosen");
        int started = host.started.size();
        page.open().answered("after closing");
        check(host.started.size() == started, "a closed view opened a picker");

        // A host that passes results on keeps the picker whatever the focus does.
        input = other.open();
        files.focusChanged(false);
        files.focusChanged(true);
        input.waits("focus, in a host that passes results on");
        files.result(host, Activity.RESULT_CANCELED, null);

        // No activity, or one without code that hears results.
        new Page(new WebFiles(), null).open().answered("no activity");
        Activity deaf = new Deaf();
        new Page(new WebFiles(), deaf).open().answered("an activity that hears no results");
        check(deaf.started.isEmpty(), "opened a picker no one hears");

        // One that hears results but passes none on: known once the first picker closed.
        host = new Host();
        files = new WebFiles();
        page = new Page(files, host);
        input = page.open();
        files.focusChanged(true);
        input.waits("before the picker shows");
        files.focusChanged(false);
        input.waits("behind the picker");
        files.focusChanged(true);
        input.answered("the picker closed unheard");

        // The focus came back while the picker still showed: the guess ends that input alone, and the result that then comes shows the host passes them on.
        input = page.open();
        check(host.started.size() == 2, "a guess kept the next input from opening a picker");
        input.waits("after a guess");
        files.focusChanged(false);
        files.focusChanged(true);
        input.answered("a wrong guess");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("a wrong guess, then chosen");
        input = page.open();
        files.focusChanged(false);
        files.focusChanged(true);
        input.waits("focus, once the host passed a result on");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("after a wrong guess", a);

        // The guess stays wrong however often it is made: the next input still opens a picker and gets its files.
        host = new Host();
        files = new WebFiles();
        page = new Page(files, host);
        for (int i = 0; i < 3; i++) {
            input = page.open();
            files.focusChanged(false);
            files.focusChanged(true);
            input.answered("guess " + i);
        }
        input = page.open();
        check(host.started.size() == 4, "repeated guesses stopped the picker");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("after repeated guesses", a);

        // NSGo's own activity always passes results on, from its first picker.
        host = new NsgoActivity();
        files = new WebFiles();
        input = new Page(files, host).open();
        files.focusChanged(false);
        files.focusChanged(true);
        input.waits("focus, in NSGo's own activity");
        files.result(host, Activity.RESULT_OK, picked(a));
        input.answered("NSGo's own activity", a);
        System.out.println("web file inputs passed");
    }
}
