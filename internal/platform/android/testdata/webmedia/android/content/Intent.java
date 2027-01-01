package android.content;

import android.net.Uri;

public class Intent {
    public static final String EXTRA_MIME_TYPES = "types", EXTRA_ALLOW_MULTIPLE = "multiple";
    public String type;
    public String[] types;
    public boolean multiple;
    public Uri data;
    public ClipData clip;

    public Intent setType(String type) {
        this.type = type;
        return this;
    }

    public Intent putExtra(String name, String[] value) {
        types = value;
        return this;
    }

    public Intent putExtra(String name, boolean value) {
        multiple = value;
        return this;
    }

    public Uri getData() {
        return data;
    }

    public ClipData getClipData() {
        return clip;
    }
}
