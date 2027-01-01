package android

import "testing"

// TestPickedFileTypesJava holds the documents UI's filter to the types Android itself gives files, here those of API 34's table.
func TestPickedFileTypesJava(t *testing.T) {
	runJava(t, "FileTypesCheck", `package dev.oneo.nsgo;

import java.util.Arrays;
import java.util.Map;

public final class FileTypesCheck {
    private static final Map<String, String> ANDROID = Map.of(
            "csv", "text/comma-separated-values",
            "js", "application/javascript", "mjs", "application/javascript",
            "jpg", "image/jpeg", "jpeg", "image/jpeg", "jpe", "image/jpeg",
            "txt", "text/plain");

    private static void check(String name, String[] offered, String... want) {
        String[] got = FileTypes.resolve(offered, ANDROID::get);
        if (!Arrays.equals(got, want)) {
            throw new AssertionError(name + ": got " + Arrays.toString(got) + ", want " + Arrays.toString(want));
        }
    }

    private static void accepted(String name, String[] accept, String... want) {
        String[] got = FileTypes.accepted(accept, ANDROID::get, type -> type.equals("text/csv") ? "csv" : null);
        if (!Arrays.equals(got, want)) {
            throw new AssertionError(name + ": got " + Arrays.toString(got) + ", want " + Arrays.toString(want));
        }
    }

    public static void main(String[] args) {
        check("every file", new String[0]);
        check("an extension Android names otherwise", new String[] {"text/csv", ".csv"}, "text/csv", "text/comma-separated-values");
        check("the same twice", new String[] {"text/csv", ".csv", "text/csv", ".csv"}, "text/csv", "text/comma-separated-values");
        check("extensions of one type", new String[] {"image/jpeg", ".jpe", ".jpeg", ".jpg"}, "image/jpeg");
        check("an extension Android does not know", new String[] {"application/yaml", ".yaml"}, "application/yaml", FileTypes.UNKNOWN);
        check("a type some of whose extensions it knows", new String[] {"text/plain", ".log", ".txt"}, "text/plain");
        check("types without extensions", new String[] {"image/*", "application/x-own"}, "image/*", "application/x-own");
        check("several", new String[] {"image/*", "text/javascript", ".js", "text/plain", ".txt"},
                "image/*", "text/javascript", "application/javascript", "text/plain");
        accepted("an input without accept", new String[] {""});
        accepted("no list", null);
        accepted("extensions alone", new String[] {".jpg", ".TXT", ".yaml"}, "image/jpeg", "text/plain", FileTypes.UNKNOWN);
        accepted("entries in one string", new String[] {"image/*, .txt"}, "image/*", "text/plain");
        accepted("a type Android names otherwise", new String[] {"text/csv"}, "text/csv", "text/comma-separated-values");
        accepted("any type among others", new String[] {"image/*", "*/*"});
        accepted("what is neither", new String[] {"pdf", "image/png"}, "image/png");
        System.out.println("ok");
    }
}
`, "FileTypes.java")
}
