package data

type TraditionalUnit struct {
	ID, Base, Factor, Source string
}

const (
	sourceCN = "国务院《关于统一我国计量制度的命令》（1959）：市制"
	sourceHK = "Weights and Measures Ordinance (Cap. 68), Schedule 1 (Hong Kong)"
	sourceTW = "Taiwanese units of measurement, https://en.wikipedia.org/wiki/Taiwanese_units_of_measurement"
	sourceJP = "Japanese units of measurement, https://en.wikipedia.org/wiki/Japanese_units_of_measurement"
	sourceKR = "Korean units of measurement, https://en.wikipedia.org/wiki/Korean_units_of_measurement"
	sourceUS = "NIST Handbook 44 (2024), Appendix C"
	sourceUK = "Weights and Measures Act 1985, Schedule 1 (United Kingdom)"
)

// The factors are exact, in the base unit of CLDR: 1 市尺 = 1/3 m and 1 市斤 = 1/2 kg (1959); 1 catty =
// 0.60478982 kg and 1 chek = 0.371475 m (Cap. 68); 1 台斤 = 0.6 kg and 1 坪 = 400/121 m² (Taiwan); 1 匁 = 3.75 g;
// 1 lb = 0.45359237 kg.
var TraditionalUnits = []TraditionalUnit{
	{"li-cn", "meter", "500", sourceCN},
	{"zhang-cn", "meter", "10/3", sourceCN},
	{"chi-cn", "meter", "1/3", sourceCN},
	{"cun-cn", "meter", "1/30", sourceCN},
	{"mu-cn", "square-meter", "2000/3", sourceCN},
	{"qing-cn", "square-meter", "200000/3", sourceCN},
	{"jin-cn", "kilogram", "1/2", sourceCN},
	{"liang-cn", "kilogram", "1/20", sourceCN},
	{"qian-cn", "kilogram", "1/200", sourceCN},
	{"dan-cn", "kilogram", "50", sourceCN},
	{"sheng-cn", "cubic-meter", "1/1000", sourceCN},
	{"dou-cn", "cubic-meter", "1/100", sourceCN},
	{"jin-hk", "kilogram", "30239491/50000000", sourceHK},
	{"liang-hk", "kilogram", "30239491/800000000", sourceHK},
	{"dan-hk", "kilogram", "30239491/500000", sourceHK},
	{"chi-hk", "meter", "14859/40000", sourceHK},
	{"cun-hk", "meter", "14859/400000", sourceHK},
	{"jin-tw", "kilogram", "3/5", sourceTW},
	{"liang-tw", "kilogram", "3/80", sourceTW},
	{"ping-tw", "square-meter", "400/121", sourceTW},
	{"jia-tw", "square-meter", "1173600/121", sourceTW},
	{"tsubo-jp", "square-meter", "400/121", sourceJP},
	{"monme-jp", "kilogram", "3/800", sourceJP},
	{"kan-jp", "kilogram", "15/4", sourceJP},
	{"kin-jp", "kilogram", "3/5", sourceJP},
	{"pyeong-kr", "square-meter", "400/121", sourceKR},
	{"hundredweight", "kilogram", "45.359237", sourceUS},
	{"hundredweight-imperial", "kilogram", "50.80234544", sourceUK},
	{"ton-imperial", "kilogram", "1016.0469088", sourceUK},
	{"pennyweight", "kilogram", "0.00155517384", sourceUS},
	{"pound-troy", "kilogram", "0.3732417216", sourceUS},
	{"peck", "cubic-meter", "0.00880976754172", sourceUS},
	{"gill-imperial", "cubic-meter", "0.0001420653125", sourceUK},
}
