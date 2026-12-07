// Differential reference for spellNumbers and readNumbers: RuleBasedNumberFormat of ICU4J 78.3
// (https://github.com/unicode-org/icu/releases/tag/release-78.3) on the inputs of tests/cases/spell-numbers.json or
// tests/cases/read-numbers.json, one vector per case in the same order, written to tests/sources/icu4j/, which
// sources_test.go compares with the Gear's answers. The inputs arrive as tab-separated lines (locale, rule set or
// empty, value); jq writes them. Run from the repository root with the ICU4J jar of Maven Central (sha1
// 6a851a53bb1f25689fc418dcc8935b0d93580adf) and Java 25:
// jq -r '.cases[] | [.params.locale, .params.rule_set // "", .value] | @tsv' tests/cases/spell-numbers.json |
//   java -cp icu4j-78.3.jar bench/reference/Icu4jSpellout.java spell > tests/sources/icu4j/spell-numbers.json
// and the same with read-numbers.json and read.
import com.ibm.icu.text.RuleBasedNumberFormat;
import com.ibm.icu.util.ULocale;
import com.ibm.icu.util.VersionInfo;
import java.io.BufferedReader;
import java.io.InputStreamReader;
import java.math.BigDecimal;
import java.nio.charset.StandardCharsets;
import java.text.ParsePosition;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;

public class Icu4jSpellout {
    // The three kinds of RBNF rule files; a rule set is in exactly one (cldr-rbnf 48.0.0).
    static final int[] KINDS = {RuleBasedNumberFormat.SPELLOUT, RuleBasedNumberFormat.ORDINAL,
            RuleBasedNumberFormat.NUMBERING_SYSTEM};

    static RuleBasedNumberFormat format(String locale, String ruleSet) {
        ULocale l = ULocale.forLanguageTag(locale);
        if (ruleSet.isEmpty()) {
            return new RuleBasedNumberFormat(l, RuleBasedNumberFormat.SPELLOUT);
        }
        for (int kind : KINDS) {
            RuleBasedNumberFormat f = new RuleBasedNumberFormat(l, kind);
            if (Arrays.asList(f.getRuleSetNames()).contains("%" + ruleSet)) {
                f.setDefaultRuleSet("%" + ruleSet);
                return f;
            }
        }
        throw new IllegalArgumentException("no public rule set %" + ruleSet);
    }

    static String spell(String locale, String ruleSet, String value) {
        return "\"text\": " + quote(format(locale, ruleSet).format(new BigDecimal(value)));
    }

    // Strict parse (the default, not lenient) with every public rule set of the kind the rule set belongs to; ICU
    // cannot limit it to one. The whole text must be consumed.
    static String read(String locale, String ruleSet, String value) {
        ParsePosition pp = new ParsePosition(0);
        Number n = format(locale, ruleSet).parse(value, pp);
        if (pp.getIndex() != value.length() || value.isEmpty()) {
            return "\"error\": " + quote("parsed " + pp.getIndex() + " of " + value.length() + " characters");
        }
        String number;
        if (n instanceof Double d) {
            if (d.isNaN() || d.isInfinite()) {
                return "\"error\": " + quote("parsed " + d);
            }
            number = new BigDecimal(Double.toString(d)).stripTrailingZeros().toPlainString();
        } else {
            number = new BigDecimal(n.toString()).stripTrailingZeros().toPlainString();
        }
        return "\"number\": " + quote(number);
    }

    static String quote(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            switch (c) {
                case '"' -> b.append("\\\"");
                case '\\' -> b.append("\\\\");
                default -> {
                    if (c < 0x20) {
                        b.append(String.format("\\u%04x", (int) c));
                    } else {
                        b.append(c);
                    }
                }
            }
        }
        return b.append('"').toString();
    }

    public static void main(String[] args) throws Exception {
        boolean spelling = args[0].equals("spell");
        BufferedReader in = new BufferedReader(new InputStreamReader(System.in, StandardCharsets.UTF_8));
        List<String> out = new ArrayList<>();
        for (String line; (line = in.readLine()) != null; ) {
            String[] f = line.split("\t", -1);
            String locale = f[0], ruleSet = f[1], value = f[2];
            String answer;
            try {
                answer = spelling ? spell(locale, ruleSet, value) : read(locale, ruleSet, value);
            } catch (RuntimeException e) {
                answer = "\"error\": " + quote(e.getClass().getSimpleName() + ": " + e.getMessage());
            }
            String params = "{\"locale\": " + quote(locale) + (ruleSet.isEmpty() ? "" : ", \"rule_set\": " + quote(ruleSet)) + "}";
            out.add("  {\"params\": " + params + ", \"value\": " + quote(value) + ", " + answer + "}");
        }
        String settings = spelling
                ? "format(java.math.BigDecimal) of RuleBasedNumberFormat(ULocale.forLanguageTag(locale), the kind holding %rule_set) after setDefaultRuleSet(%rule_set); SPELLOUT and its default rule set without rule_set"
                : "strict parse(text, ParsePosition) of RuleBasedNumberFormat(ULocale.forLanguageTag(locale), SPELLOUT, or the kind holding %rule_set), every public rule set of it; an error unless the whole text is read";
        System.out.println("{\n \"reference\": {\"name\": \"ICU4J\", \"version\": " + quote(VersionInfo.ICU_VERSION.getMajor() + "." + VersionInfo.ICU_VERSION.getMinor())
                + ", \"runtime\": " + quote("OpenJDK " + Runtime.version()) + ", \"settings\": " + quote(settings) + "},");
        System.out.println(" \"vectors\": [\n" + String.join(",\n", out) + "\n ]\n}");
    }
}
