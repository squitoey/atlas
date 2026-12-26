/*
 * Copyright 2026 The atlas Authors
 * Licensed under the Apache License, Version 2.0
 */
package fixture;

public class Allowed {
    private static final String URL = "http://example.test/a";

    /** @deprecated use {@link #text()} */
    @Deprecated
    public String oldText() {
        return text();
    }

    //noinspection unused
    public String text() {
        String s = URL; // NOSONAR fixture
        // CHECKSTYLE:OFF
        return """
            // inside a text block
            """ + s;
    }
}
