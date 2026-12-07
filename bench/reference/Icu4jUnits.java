// Differential reference for convertUnits: UnitsConverter of ICU4J 78.3
// (https://github.com/unicode-org/icu/releases/tag/release-78.3), which converts CLDR 48 unit identifiers with
// java.math.BigDecimal in MathContext.DECIMAL128, on the inputs of tests/cases/convert-units.json, one vector per case
// in the same order, unrounded (the case's places and significant are not applied), written to
// tests/sources/icu4j/convert-units.json, which sources_test.go compares with the Gear's answers. The inputs arrive as
// tab-separated lines (number, unit, target unit); jq writes them. Run from the repository root with the ICU4J jar of
// Maven Central (sha1 6a851a53bb1f25689fc418dcc8935b0d93580adf) and Java 25:
// jq -r '.cases[] | [.value.number, .value.unit, .params.to] | @tsv' tests/cases/convert-units.json |
//   java -cp icu4j-78.3.jar bench/reference/Icu4jUnits.java > tests/sources/icu4j/convert-units.json
import com.ibm.icu.impl.units.UnitsConverter;
import com.ibm.icu.util.VersionInfo;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;

public class Icu4jUnits {
    static String quote(String s) {
        return "\"" + s.replace("\\", "\\\\").replace("\"", "\\\"") + "\"";
    }

    public static void main(String[] args) throws Exception {
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        List<String> out = new ArrayList<>();
        for (String line; (line = in.readLine()) != null; ) {
            String[] f = line.split("\t", -1);
            String answer;
            try {
                BigDecimal n = new UnitsConverter(f[1], f[2]).convert(new BigDecimal(f[0]));
                answer = "\"number\": " + quote(n.stripTrailingZeros().toPlainString());
            } catch (RuntimeException e) {
                answer = "\"error\": " + quote(e.getClass().getSimpleName() + ": " + e.getMessage());
            }
            out.add("  {\"value\": {\"number\": " + quote(f[0]) + ", \"unit\": " + quote(f[1]) + "}, \"params\": {\"to\": "
                    + quote(f[2]) + "}, " + answer + "}");
        }
        System.out.println("{\n \"reference\": {\"name\": \"ICU4J\", \"version\": " + quote(VersionInfo.ICU_VERSION.getMajor()
                + "." + VersionInfo.ICU_VERSION.getMinor()) + ", \"runtime\": " + quote("OpenJDK " + Runtime.version())
                + ", \"settings\": \"new com.ibm.icu.impl.units.UnitsConverter(unit, to).convert(new BigDecimal(number)), unrounded\"},");
        System.out.println(" \"vectors\": [\n" + String.join(",\n", out) + "\n ]\n}");
    }
}
