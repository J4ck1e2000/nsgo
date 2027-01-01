package android.content.pm;

import android.content.Intent;

public class PackageManager {
    public static final int MATCH_DEFAULT_ONLY = 0x10000;

    public String handler;
    public boolean nullActivityInfo;
    public RuntimeException failure;

    public ResolveInfo resolveActivity(Intent intent, int flags) {
        if (failure != null) throw failure;
        if (handler == null) return null;
        ResolveInfo info = new ResolveInfo();
        if (!nullActivityInfo) {
            info.activityInfo = new ActivityInfo();
            info.activityInfo.packageName = handler;
        }
        return info;
    }
}
