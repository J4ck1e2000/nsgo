package android.content.pm;

public class PackageManager {
    /** The app's own provider "app.files", which other apps cannot reach, its exported "app.documents", and another app's "other.files". */
    public ProviderInfo resolveContentProvider(String authority, int flags) {
        ProviderInfo info = new ProviderInfo();
        info.packageName = authority.startsWith("app.") ? "app.example" : "other.example";
        info.exported = authority.equals("app.documents");
        return info;
    }
}
