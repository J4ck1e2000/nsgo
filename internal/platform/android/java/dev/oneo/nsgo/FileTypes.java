package dev.oneo.nsgo;

import java.util.LinkedHashSet;
import java.util.Locale;
import java.util.function.UnaryOperator;

/**
 * The media types the documents UI filters files by. A file on the device has
 * the type Android's own table gives its extension, which is often not the
 * registered one and differs between versions: text/comma-separated-values for
 * .csv, application/javascript for .js. Plain Java, so host JVM tests run it.
 */
final class FileTypes {
    /** The type Android gives a file whose extension its table lacks. */
    static final String UNKNOWN = "application/octet-stream";

    private FileTypes() {}

    /**
     * Returns the media types in offered, where the extensions a type stands
     * for follow it (".csv"), with the types typeOf gives those extensions, and
     * UNKNOWN for a type none of whose extensions it knows.
     */
    static String[] resolve(String[] offered, UnaryOperator<String> typeOf) {
        LinkedHashSet<String> types = new LinkedHashSet<>();
        for (int i = 0; i < offered.length; ) {
            types.add(offered[i++]);
            boolean named = false, known = false;
            for (; i < offered.length && offered[i].startsWith("."); i++) {
                named = true;
                String type = typeOf.apply(offered[i].substring(1));
                if (type == null) continue;
                known = true;
                types.add(type);
            }
            if (named && !known) types.add(UNKNOWN);
        }
        return types.toArray(new String[0]);
    }

    /**
     * Returns the media types of an HTML input's accept, whose entries are
     * types or extensions (".csv"), none for any file: each type with the one
     * Android gives its files, and each extension's, UNKNOWN where Android has
     * none.
     */
    static String[] accepted(String[] accept, UnaryOperator<String> typeOf, UnaryOperator<String> extensionOf) {
        LinkedHashSet<String> types = new LinkedHashSet<>();
        if (accept == null) return new String[0];
        for (String entries : accept) {
            for (String entry : entries == null ? new String[0] : entries.split(",")) {
                entry = entry.trim().toLowerCase(Locale.ROOT);
                if (entry.equals("*/*")) return new String[0];
                if (entry.startsWith(".")) {
                    String type = typeOf.apply(entry.substring(1));
                    types.add(type == null ? UNKNOWN : type);
                } else if (entry.indexOf('/') > 0) {
                    types.add(entry);
                    String extension = extensionOf.apply(entry), type = extension == null ? null : typeOf.apply(extension);
                    if (type != null) types.add(type);
                }
            }
        }
        return types.toArray(new String[0]);
    }
}
