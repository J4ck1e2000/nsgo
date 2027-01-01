package android.net;

public class Uri {
    private final String text;

    private Uri(String text) {
        this.text = text;
    }

    public static Uri parse(String text) {
        return new Uri(text);
    }

    public String getScheme() {
        return text.substring(0, text.indexOf(':'));
    }

    public String getAuthority() {
        String rest = text.substring(text.indexOf(':') + 3);
        int end = rest.indexOf('/');
        return end < 0 ? rest : rest.substring(0, end);
    }

    @Override
    public String toString() {
        return text;
    }
}
