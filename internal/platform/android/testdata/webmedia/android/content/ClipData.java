package android.content;

import android.net.Uri;
import java.util.List;

public class ClipData {
    private final List<Uri> uris;

    public ClipData(List<Uri> uris) {
        this.uris = uris;
    }

    public int getItemCount() {
        return uris.size();
    }

    public Item getItemAt(int i) {
        return new Item(uris.get(i));
    }

    public static class Item {
        private final Uri uri;

        Item(Uri uri) {
            this.uri = uri;
        }

        public Uri getUri() {
            return uri;
        }
    }
}
