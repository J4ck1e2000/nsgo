package dev.oneo.nsgo;

import android.app.Activity;
import android.content.ActivityNotFoundException;
import android.content.Context;
import android.content.Intent;

public final class OpenURLCheck {
    private static final String OWN = "dev.oneo.nsgo.app";

    private static void check(boolean cond, String msg) {
        if (!cond) throw new AssertionError(msg);
    }

    private static <T extends Context> T setup(T context, String handler) {
        context.packageName = OWN;
        context.packageManager.handler = handler;
        return context;
    }

    private static void browser(Intent intent, String url, boolean newTask, String when) {
        check(Intent.ACTION_MAIN.equals(intent.action), when + ": action " + intent.action + ", want ACTION_MAIN");
        check(intent.categories.contains(Intent.CATEGORY_LAUNCHER), when + ": main intent lacks CATEGORY_LAUNCHER");
        check(intent.selector != null, when + ": no selector");
        check(Intent.ACTION_MAIN.equals(intent.selector.action), when + ": selector action " + intent.selector.action);
        check(intent.selector.categories.contains(Intent.CATEGORY_APP_BROWSER),
                when + ": selector lacks CATEGORY_APP_BROWSER");
        check(intent.data != null && url.equals(intent.data.toString()),
                when + ": data " + intent.data + ", want " + url);
        check(((intent.flags & Intent.FLAG_ACTIVITY_NEW_TASK) != 0) == newTask,
                when + ": NEW_TASK flag wrong: " + intent.flags);
    }

    private static void view(Intent intent, String url, boolean newTask, String when) {
        check(Intent.ACTION_VIEW.equals(intent.action), when + ": action " + intent.action + ", want ACTION_VIEW");
        check(intent.selector == null, when + ": unexpected selector");
        check(intent.data != null && url.equals(intent.data.toString()),
                when + ": data " + intent.data + ", want " + url);
        check(((intent.flags & Intent.FLAG_ACTIVITY_NEW_TASK) != 0) == newTask,
                when + ": NEW_TASK flag wrong: " + intent.flags);
    }

    public static void main(String[] args) {
        String other = "com.example.browser";
        String https = "https://app.example/verified";
        String http = "http://app.example/verified";

        // The app's own verified http/https links open the browser, not the app.
        for (String url : new String[] {https, http, "HTTPS://app.example/case"}) {
            browser(OpenURL.activityIntent(setup(new Activity(), OWN), url), url, false, "own Activity " + url);
            browser(OpenURL.activityIntent(setup(new Context(), OWN), url), url, true, "own Context " + url);
        }

        // A link another app handles keeps ACTION_VIEW for that app.
        for (String url : new String[] {https, http}) {
            view(OpenURL.activityIntent(setup(new Activity(), other), url), url, false, "other Activity " + url);
            view(OpenURL.activityIntent(setup(new Context(), other), url), url, true, "other Context " + url);
        }

        // The app's own url_schemes still return to the app through ACTION_VIEW.
        String custom = "dev.oneo.nsgo.app://callback?x=1";
        view(OpenURL.activityIntent(setup(new Activity(), OWN), custom), custom, false, "own scheme Activity");
        view(OpenURL.activityIntent(setup(new Context(), OWN), custom), custom, true, "own scheme Context");

        // No handler, missing activity info, a throwing package manager, or none at all keep ACTION_VIEW.
        view(OpenURL.activityIntent(setup(new Context(), null), https), https, true, "null handler");

        Context noInfo = setup(new Context(), OWN);
        noInfo.packageManager.nullActivityInfo = true;
        view(OpenURL.activityIntent(noInfo, https), https, true, "null activity info");

        Context throwing = setup(new Context(), OWN);
        throwing.packageManager.failure = new SecurityException("denied");
        view(OpenURL.activityIntent(throwing, https), https, true, "throwing package manager");

        Context noPm = setup(new Context(), OWN);
        noPm.packageManager = null;
        view(OpenURL.activityIntent(noPm, https), https, true, "null package manager");

        // open() reports whether startActivity accepted the intent.
        Activity started = setup(new Activity(), OWN);
        check(OpenURL.open(started, https), "startActivity success should return true");
        browser(started.launched, https, false, "open launched");

        Activity missing = setup(new Activity(), OWN);
        missing.startFailure = new ActivityNotFoundException();
        check(!OpenURL.open(missing, https), "ActivityNotFoundException should return false");

        Activity denied = setup(new Activity(), OWN);
        denied.startFailure = new SecurityException();
        check(!OpenURL.open(denied, https), "SecurityException should return false");

        System.out.println("ok");
    }
}
