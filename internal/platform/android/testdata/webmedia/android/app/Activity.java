package android.app;

import android.content.Context;
import android.content.Intent;
import java.util.ArrayList;
import java.util.List;

public class Activity extends Context {
    public static final int RESULT_OK = -1, RESULT_CANCELED = 0;
    public final List<Intent> started = new ArrayList<>();
    /** What starting an activity throws, as when none can pick. */
    public RuntimeException failure;

    public void startActivityForResult(Intent intent, int request) {
        if (failure != null) throw failure;
        started.add(intent);
    }

    protected void onActivityResult(int request, int result, Intent data) {}
}
