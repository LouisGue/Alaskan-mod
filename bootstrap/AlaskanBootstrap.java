import java.io.DataInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;

/** Bridges arguments over stdin so Minecraft's session token is not in the process command line. */
public final class AlaskanBootstrap {
    public static void main(String[] args) throws Exception {
        DataInputStream input = new DataInputStream(System.in);
        int count = input.readInt();
        if (count < 1 || count > 128) throw new IllegalArgumentException("Invalid argument count");
        String[] game = new String[count];
        for (int i = 0; i < count; i++) {
            int length = input.readInt();
            if (length < 0 || length > 65536) throw new IllegalArgumentException("Invalid argument length");
            byte[] data = input.readNBytes(length);
            if (data.length != length) throw new IllegalArgumentException("Incomplete argument");
            game[i] = new String(data, StandardCharsets.UTF_8);
        }
        System.setIn(InputStream.nullInputStream());
        Class.forName("net.fabricmc.loader.impl.launch.knot.KnotClient")
            .getMethod("main", String[].class).invoke(null, (Object) game);
    }
}
