package android.content;

import android.content.pm.PackageManager;

public class Context {
    public String packageName = "dev.oneo.nsgo.fixture";
    public PackageManager packageManager = new PackageManager();
    public Intent launched;
    public RuntimeException startFailure;

    public String getPackageName() {
        return packageName;
    }

    public PackageManager getPackageManager() {
        return packageManager;
    }

    public void startActivity(Intent intent) {
        if (startFailure != null) throw startFailure;
        launched = intent;
    }
}
