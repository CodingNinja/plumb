package app;

import java.util.List;

/** A frame decoder. */
@Service
public class Decoder<T extends Frame> implements Closeable {
    public static final int MAX = 8;
    private final List<T> frames = new ArrayList<>();

    public Decoder(int depth) {
        this.depth = depth;
    }

    /** Decodes bytes. */
    @Override
    public Frame decode(byte[] bytes, int off)
            throws IOException {
        String s = "}{";
        if (bytes.length > 4) { return null; }
        return new Frame();
    }

    private static <U> Map<String, U> index(List<U> items) {
        return null;
    }

    @Test
    void decodesShort() {}

    interface Listener {
        void onFrame(Frame f);
    }

    enum Mode { FAST, SLOW }
}

interface Source {
    Frame next();
}

record Pair(int a, int b) {}
