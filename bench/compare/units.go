package compare

import (
	"strconv"
	"sync"

	units "github.com/bcicen/go-units"
	"github.com/martinlindhe/unit"

	"github.com/ZhijieGears/quantity/gen"
	"github.com/ZhijieGears/quantity/ops"

	"github.com/ZhijieGears/quantity/bench/tables"
)

var precisionOf = func(c map[string]any) ops.Precision {
	p := ops.Precision{Mode: gen.RoundingMode(param(c, "mode", string(gen.RoundingModeHalfEven))), Significant: int(param(c, "significant", 0.0))}
	if v, ok := param[any](c, "places", nil).(float64); ok {
		n := int(v)
		p.Places = &n
	}
	return p
}

func ownConvertUnits(c map[string]any) string {
	r := tables.Units().Convert(param(c, "to", ""), precisionOf(c), gen.UnitValue{
		Number: gen.Decimal(field(c, "number")), Unit: field(c, "unit"),
	})
	if p, ok := r.Problem.Get(); ok {
		return problem(string(p))
	}
	return r.Number.Value
}

func floatAnswer(c map[string]any, v float64) string {
	if _, ok := param[any](c, "significant", nil).(float64); ok {
		return unsupported
	}
	if places, ok := param[any](c, "places", nil).(float64); ok {
		return positiveZero(strconv.FormatFloat(v, 'f', int(places), 64))
	}
	return positiveZero(strconv.FormatFloat(v, 'f', -1, 64))
}

func goUnitsConvert(c map[string]any) string {
	v, err := strconv.ParseFloat(field(c, "number"), 64)
	if err != nil {
		return problem("not_a_number")
	}
	from, err := units.Find(field(c, "unit"))
	if err != nil {
		return problem("unknown_unit")
	}
	to, err := units.Find(param(c, "to", ""))
	if err != nil {
		return problem("unknown_unit")
	}
	r, err := units.ConvertFloat(v, from, to)
	if err != nil {
		return problem("incompatible_units")
	}
	return floatAnswer(c, r.Float())
}

type scaled struct {
	dim    string
	factor float64
}

var martinlindheUnits = sync.OnceValue(func() map[string]scaled {
	m := map[string]scaled{}
	add := func(dim string, us map[string]float64) {
		for id, f := range us {
			m[id] = scaled{dim, f}
		}
	}
	add("length", map[string]float64{
		"meter": float64(unit.Meter), "centimeter": float64(unit.Centimeter), "millimeter": float64(unit.Millimeter),
		"kilometer": float64(unit.Kilometer), "foot": float64(unit.Foot), "inch": float64(unit.Inch), "yard": float64(unit.Yard),
		"mile": float64(unit.Mile), "nautical-mile": float64(unit.NauticalMile), "furlong": float64(unit.Furlong),
		"chain": float64(unit.Chain), "rod": float64(unit.Rod), "fathom": float64(unit.Fathom),
		"light-year": float64(unit.LightYear),
	})
	add("mass", map[string]float64{
		"kilogram": float64(unit.Kilogram), "gram": float64(unit.Gram), "milligram": float64(unit.Milligram),
		"tonne": float64(unit.Tonne), "pound": float64(unit.AvoirdupoisPound), "ounce": float64(unit.AvoirdupoisOunce),
		"grain": float64(unit.TroyGrain), "stone": float64(unit.UkStone), "ounce-troy": float64(unit.TroyOunce),
		"pound-troy": float64(unit.TroyPound), "hundredweight": float64(unit.ShortHundredweight),
		"hundredweight-imperial": float64(unit.LongHundredweight), "ton": float64(unit.AvoirdupoisPound) * 2000,
	})
	add("area", map[string]float64{
		"square-meter": float64(unit.SquareMeter), "square-kilometer": float64(unit.SquareKilometer),
		"square-foot": float64(unit.SquareFoot), "square-mile": float64(unit.SquareMile), "acre": float64(unit.Acre),
		"hectare": float64(unit.Hectare), "ping-tw": float64(unit.TWPing), "jia-tw": float64(unit.TWJia),
	})
	add("volume", map[string]float64{
		"cubic-meter": float64(unit.CubicMeter), "liter": float64(unit.Liter), "milliliter": float64(unit.Milliliter),
		"cubic-centimeter": float64(unit.CubicCentimeter), "cubic-foot": float64(unit.CubicFoot),
		"gallon": float64(unit.USLiquidGallon), "gallon-imperial": float64(unit.ImperialGallon),
		"fluid-ounce": float64(unit.USFluidOunce), "fluid-ounce-imperial": float64(unit.ImperialFluidOunce),
		"cup": float64(unit.USCup), "tablespoon": float64(unit.USTableSpoon), "teaspoon": float64(unit.USTeaSpoon),
		"bushel": float64(unit.USBushel), "peck": float64(unit.USPeck), "gill-imperial": float64(unit.ImperialGill),
	})
	add("energy", map[string]float64{
		"joule": float64(unit.Joule), "kilowatt-hour": float64(unit.KilowattHour), "calorie": float64(unit.Gramcalorie),
		"kilocalorie": float64(unit.Kilocalorie),
	})
	add("pressure", map[string]float64{
		"pascal": float64(unit.Pascal), "bar": float64(unit.Bar), "megapascal": float64(unit.Megapascal),
		"atmosphere": float64(unit.Atmosphere), "pound-force-per-square-inch": float64(unit.PoundsPerSquareInch),
	})
	add("speed", map[string]float64{
		"meter-per-second": float64(unit.MetersPerSecond), "kilometer-per-hour": float64(unit.KilometersPerHour),
		"mile-per-hour": float64(unit.MilesPerHour), "knot": float64(unit.Knot),
	})
	add("duration", map[string]float64{
		"second": float64(unit.Second), "hour": float64(unit.Hour), "day": float64(unit.Day), "week": float64(unit.Week),
	})
	add("datasize", map[string]float64{
		"bit": float64(unit.Bit), "byte": float64(unit.Byte), "megabyte": float64(unit.Megabyte),
		"kibibyte": float64(unit.Kibibyte), "gibibyte": float64(unit.Gibibyte),
	})
	add("angle", map[string]float64{
		"radian": float64(unit.Radian), "degree": float64(unit.Degree), "arc-minute": float64(unit.Arcminute),
	})
	add("power", map[string]float64{"watt": float64(unit.Watt)})
	add("force", map[string]float64{
		"newton": float64(unit.Newton), "pound-force": float64(unit.PoundForce), "kilogram-force": float64(unit.KilogramForce),
	})
	return m
})

var martinlindheTemperatures = map[string][2]func(float64) float64{
	"celsius":    {func(v float64) float64 { return unit.FromCelsius(v).Kelvin() }, func(k float64) float64 { return unit.FromKelvin(k).Celsius() }},
	"fahrenheit": {func(v float64) float64 { return unit.FromFahrenheit(v).Kelvin() }, func(k float64) float64 { return unit.FromKelvin(k).Fahrenheit() }},
	"kelvin":     {func(v float64) float64 { return v }, func(k float64) float64 { return k }},
	"rankine":    {func(v float64) float64 { return unit.FromRankine(v).Kelvin() }, func(k float64) float64 { return unit.FromKelvin(k).Rankine() }},
}

func martinlindheConvert(c map[string]any) string {
	v, err := strconv.ParseFloat(field(c, "number"), 64)
	if err != nil {
		return problem("not_a_number")
	}
	from, to := field(c, "unit"), param(c, "to", "")
	if tf, ok := martinlindheTemperatures[from]; ok {
		if tt, ok := martinlindheTemperatures[to]; ok {
			return floatAnswer(c, tt[1](tf[0](v)))
		}
		return problem("incompatible_units")
	}
	f, ok := martinlindheUnits()[from]
	t, ok2 := martinlindheUnits()[to]
	switch {
	case !ok || !ok2:
		return problem("unknown_unit")
	case f.dim != t.dim:
		return problem("incompatible_units")
	}
	return floatAnswer(c, v*f.factor/t.factor)
}
