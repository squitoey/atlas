package fixture;

/**
 * Javadoc is a comment too.
 */
public class Refused {
    private static final String URL = "http://example.test/a"; // trailing note
    private static final char SLASH = '/';

    /* block */
    public String text() {
        return """
            // inside a text block
            """;
    }
}
