// Differential reference for roundNumbers: java.math.BigDecimal of Java 25
// (https://docs.oracle.com/en/java/javase/25/docs/api/java.base/java/math/BigDecimal.html), setScale(places, mode)
// for decimal places and round(new MathContext(significant, mode)) for significant digits, on the inputs of
// tests/cases/round-numbers.json, one vector per case in the same order, written to
// tests/sources/java-bigdecimal/round-numbers.json, which sources_test.go compares with the Gear's answers. A case
// Java cannot express (half_ceiling, half_floor, an increment) gets a skip with why. The inputs arrive as
// tab-separated lines (value, mode, places, significant, increment, the last three empty when absent); jq writes
// them. Run from the repository root:
// jq -r '.cases[] | [.value, .params.mode, .params.places // "", .params.significant // "", .params.increment // ""] | @tsv' \
//   tests/cases/round-numbers.json | java bench/reference/BigDecimalRound.java > tests/sources/java-bigdecimal/round-numbers.json
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.math.BigDecimal;
import java.math.MathContext;
import java.math.RoundingMode;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

public class BigDecimalRound {
    static final Map<String, RoundingMode> MODES = Map.of("half_even", RoundingMode.HALF_EVEN, "half_up",
            RoundingMode.HALF_UP, "half_down", RoundingMode.HALF_DOWN, "up", RoundingMode.UP, "down", RoundingMode.DOWN,
            "ceiling", RoundingMode.CEILING, "floor", RoundingMode.FLOOR);

    static String quote(String s) {
        return "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"") + "\"";
    }

    static String answer(String value, String mode, String places, String significant, String increment) {
        RoundingMode m = MODES.get(mode);
        if (m == null) {
            return "\"skip\": " + quote("java.math.RoundingMode has no " + mode);
        }
        if (!increment.isEmpty()) {
            return "\"skip\": \"java.math.BigDecimal has no rounding to an increment\"";
        }
        try {
            BigDecimal x = new BigDecimal(value);
            BigDecimal r = !significant.isEmpty() ? x.round(new MathContext(Integer.parseInt(significant), m))
                    : x.setScale(places.isEmpty() ? 0 : Integer.parseInt(places), m);
            return "\"number\": " + quote(r.toPlainString());
        } catch (RuntimeException e) {
            return "\"error\": " + quote(e.getClass().getSimpleName() + ": " + e.getMessage());
        }
    }

    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        List<String> out = new ArrayList<>();
        for (String line; (line = in.readLine()) != null; ) {
            String[] f = line.split("\t", -1);
            StringBuilder params = new StringBuilder("{\"mode\": " + quote(f[1]));
            if (!f[2].isEmpty()) params.append(", \"places\": ").append(f[2]);
            if (!f[3].isEmpty()) params.append(", \"significant\": ").append(f[3]);
            if (!f[4].isEmpty()) params.append(", \"increment\": ").append(quote(f[4]));
            out.add("  {\"value\": " + quote(f[0]) + ", \"params\": " + params + "}, " + answer(f[0], f[1], f[2], f[3], f[4]) + "}");
        }
        System.out.println("{\n \"reference\": {\"name\": \"java.math.BigDecimal\", \"version\": " + quote(String.valueOf(Runtime.version().feature()))
                + ", \"runtime\": " + quote("OpenJDK " + Runtime.version())
                + ", \"settings\": \"new BigDecimal(value), then round(new MathContext(significant, mode)) when significant is given, else setScale(places or 0, mode); toPlainString\"},");
        System.out.println(" \"vectors\": [\n" + String.join(",\n", out) + "\n ]\n}");
    }
}
