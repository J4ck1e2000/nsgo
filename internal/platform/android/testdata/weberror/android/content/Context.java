package android.content;

import android.content.pm.PackageManager;
import android.content.res.Resources;

public class Context {
    public Resources getResources() {
        return new Resources();
    }

    public PackageManager getPackageManager() {
        return new PackageManager();
    }

    public int checkSelfPermission(String permission) {
        return 0;
    }

    public Resources.Theme getTheme() {
        return new Resources.Theme();
    }
}
