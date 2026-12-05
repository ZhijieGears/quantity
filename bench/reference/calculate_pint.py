# Differential reference for calculateQuantities: evaluates every case of tests/cases/calculate-quantities.json with
# pint 0.26.2 (https://github.com/hgrecco/pint) on exact fractions and prints each case whose result differs, then
# the count. pint names units its own way, so CLDR 48 unit identifiers are mapped to pint's below; jin-cn and mu-cn,
# which pint lacks, are defined as in ops/units_traditional.go (国务院《关于统一我国计量制度的命令》（1959）).
# Run with python -I calculate_pint.py ../../tests/cases/calculate-quantities.json in a venv with pint==0.26.2.
import json
import re
import sys
from decimal import Decimal
from fractions import Fraction

import pint

ureg = pint.UnitRegistry(non_int_type=Fraction, autoconvert_offset_to_baseunit=False)
ureg.define("jin_cn = 1/2 * kilogram")
ureg.define("mu_cn = 2000/3 * meter ** 2")
ureg.define("hundred_kilometer = 100 * kilometer")

units = {
    "foot": "foot", "inch": "inch", "kilometer": "kilometer", "hour": "hour", "kilogram": "kilogram",
    "meter": "meter", "square-meter": "meter ** 2", "mile": "mile", "celsius": "degree_Celsius",
    "fahrenheit": "degree_Fahrenheit", "kelvin": "kelvin", "second": "second", "newton": "newton",
    "meter-per-square-second": "meter / second ** 2", "acre": "acre",
    "liter-per-100-kilometer": "liter / hundred_kilometer", "mile-per-gallon": "mile / gallon",
    "degree": "degree", "radian": "radian", "gram": "gram", "centimeter": "centimeter", "parsec": "parsec",
    "hectare": "hectare", "jin-cn": "jin_cn", "mu-cn": "mu_cn", "kilometer-per-hour": "kilometer / hour",
    "meter-per-second": "meter / second",
}

token = re.compile(r"\s*(?:(?P<num>[0-9.]+(?:[eE][-+]?[0-9]+)?)(?:\s+(?P<unit>[a-z][a-z0-9-]*))?|(?P<op>[-+*/()]))")


def translate(text):
    out, pos = [], 0
    while pos < len(text.rstrip()):
        m = token.match(text, pos)
        if not m:
            raise SyntaxError(text)
        pos = m.end()
        if m["op"]:
            out.append(m["op"])
            continue
        sign = ""
        # A minus that starts an operand belongs to the number: pint 0.26.2 refuses to negate a temperature.
        if out and out[-1] == "-" and (len(out) == 1 or out[-2] in "+-*/("):
            sign = out.pop()
        n = "Fraction(%r)" % (sign + str(Decimal(m["num"])))
        if m["unit"]:
            if m["unit"] not in units:
                raise pint.UndefinedUnitError(m["unit"])
            out.append("Q(%s, %r)" % (n, units[m["unit"]]))
        else:
            out.append(n)
    return " ".join(out)


def problem(err):
    if isinstance(err, pint.OffsetUnitCalculusError):
        return "offset_unit"
    if isinstance(err, pint.DimensionalityError):
        return "incompatible_units"
    if isinstance(err, ZeroDivisionError):
        return "division_by_zero"
    if isinstance(err, pint.UndefinedUnitError):
        return "unknown_unit"
    if isinstance(err, SyntaxError):
        return "not_an_expression"
    return type(err).__name__


def evaluate(case):
    to = case.get("params", {}).get("to")
    if to is not None and to not in units:
        return {"problem": "unknown_unit"}
    try:
        v = eval(translate(case["value"]), {"Q": ureg.Quantity, "Fraction": Fraction})
        if not isinstance(v, ureg.Quantity):
            v = ureg.Quantity(v)
        if to is None:
            if not v.dimensionless:
                return {"problem": "incompatible_units"}
            return {"number": v.to("dimensionless").magnitude}
        target = ureg.Unit(units[to])
        try:
            return {"number": v.to(target).magnitude}
        except pint.DimensionalityError:
            # Units of reciprocal dimensions convert by the reciprocal (UTS #35 part 6 section 4).
            return {"number": (1 / v).to(target).magnitude}
    except Exception as err:
        return {"problem": problem(err)}


def same(want, got):
    if "problem" in want or "problem" in got:
        return want.get("problem") == got.get("problem")
    w, g = Fraction(Decimal(want["number"])), Fraction(got["number"])
    if want.get("exact"):
        return w == g
    return w == g or abs(w - g) <= abs(w) * Fraction(1, 10**13)


cases = json.load(open(sys.argv[1]))["cases"]
agree = 0
for c in cases:
    got = evaluate(c)
    if same(c, got):
        agree += 1
    else:
        print("differs:", json.dumps(c, ensure_ascii=False), "pint:", got)
print("agree %d/%d" % (agree, len(cases)))
