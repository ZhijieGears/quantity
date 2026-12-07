# quantity

数、金额与带单位的量：修约、按比例分摊、币种与小数位、按汇率换算、单位换算与计算、数的文字读写与中文大写。每个操作收一批值（最多 1000 个），按顺序给出每个值的结果；处理不了的值在结果里带 `problem`，不是错误；错误只用于整个请求无法处理的情况。`problem` 的取值随操作增多，调用方遇到不认识的值，按“这个值处理不了”处理。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：[`tests/cases/`](tests/cases/)。
- Go：`github.com/ZhijieGears/quantity`；`quantity.New(dataDir, config)` 读数据包目录、实现生成的 `gen.Handler`，并给出它的加载单位（`*gearkit.Units`）；`quantity.Open(dataDir, config)` 给出 `http.Handler`。launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。
- 单独运行：`gear-quantity serve --data DIR` 加 `--socket PATH` 或 `--port N`，`--config FILE` 给配置；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 加载单位：数据包 `iso4217`、`units` 与 `spellout`（各自连同从它读出的表），加上自己的表 `decimal`（大数的常数与 10 的幂）与 `chinese`（大写日期的读法）。默认都在启动时加载，配置的 `lazy` 列出第一次用到时才加载的（例如 `["spellout"]`）。

| 操作 | 做什么 |
| --- | --- |
| `roundNumbers` | 修约到小数位、有效数字或修约间隔（0.05、0.5、0.2、1000） |
| `allocateAmounts` | 按权重分摊总数，份额之和恰好等于总数，四种尾差处理 |
| `describeCurrencies` | 按日期查 ISO 4217 的币种：状态、数字代码、名称、小数位 |
| `roundAmounts` | 金额按币种那一天的小数位修约 |
| `convertCurrencies` | 按调用方给的汇率换算，修约到目标币种的小数位；Gear 不取汇率 |
| `convertUnits` | 单位换算：CLDR 的单位标识与各地的传统单位，精确计算 |
| `calculateQuantities` | 带单位的计算：`3 foot + 2 inch`、`60 kilometer / 1.5 hour`，结果写成要的单位 |
| `spellNumbers` | 按语言把数写成文字：CLDR 的 RBNF 规则（基数、序数、年份、语法性别与格，`21st`，罗马数字） |
| `readNumbers` | 把这样写的文字读回精确的数 |
| `describeSpellout` | 一个语言标签用哪个区域的规则、有哪些规则集 |
| `writeChineseAmounts`、`readChineseAmounts` | 中文大写金额，按人民银行的票据填写规定 |
| `writeChineseDates`、`readChineseDates` | 票据的中文大写出票日期 |

数一律是十进制字符串，不用二进制浮点：可带符号、小数点与指数（`-12.50`、`1.25E-3`），指数超出 ±1000 报 `out_of_range`；结果不带指数，零不带负号。修约在精确值上做，九种方式（`half_even` 是 ISO 80000-1 附录 B 的规则 A、GB/T 8170 的四舍六入五成双；`half_up` 是规则 B、四舍五入，负数按绝对值）；0.5 与 0.2 单位修约照 GB/T 8170 3.3 节，即修约间隔 0.5、0.2（或 5、20……）。

功能目录分给这个 Gear 的功能：

- 数字、金额与日期的文字形式：按语言读写（例如中文大写、英文的 words）与解析
- 单位换算（含各地的传统单位）与带单位的计算
- 数值修约规则：四舍五入、四舍六入五成双等（ISO 80000-1 与各国标准）
- 按比例分摊与尾差处理
- 币种与精度（ISO 4217）；按给定汇率换算（汇率由 launchpad 传入）

每个功能做到了哪一步、依据哪些标准与法规、比过哪些候选、选了哪个：[`candidates.yaml`](candidates.yaml)。

单位是 CLDR 48 的单位标识（UTS #35 第 6 部分）：`meter`、`fluid-ounce-imperial`、`kilometer-per-hour`、`square-foot`，带 SI 与二进制前缀、`square`/`cubic`/`powN` 与 `per`。CLDR 没有的传统单位用地区后缀：市制 `chi-cn`（1/3 米）、`cun-cn`、`zhang-cn`、`li-cn`、`mu-cn`（2000/3 平方米）、`qing-cn`、`jin-cn`（0.5 千克）、`liang-cn`、`qian-cn`、`dan-cn`、`sheng-cn`、`dou-cn`；香港 `jin-hk`、`liang-hk`、`dan-hk`、`chi-hk`、`cun-hk`；台湾 `jin-tw`、`liang-tw`、`ping-tw`、`jia-tw`；日本 `tsubo-jp`、`monme-jp`、`kan-jp`、`kin-jp`（尺、寸、間、里用 CLDR 的 `shaku-length`、`sun`、`ken`、`ri-jp`）；韩国 `pyeong-kr`；美制与英制 `hundredweight`、`hundredweight-imperial`、`ton-imperial`、`pennyweight`、`pound-troy`、`peck`、`gill-imperial`。每个的来源写在 [`data/units_traditional.go`](data/units_traditional.go)。CLDR 48 的两处错误在构建时改正：日本的尺（`shaku_to_m`，CLDR 是 4/121 米，按 1891 年《度量衡法》是 10/33 米）与金衡盎司（`ounce-troy`，CLDR 是舍入过的 31.10348 克，按 NIST Handbook 44 是 31.1034768 克）。

数的文字读写照 ICU4J 78.3 的 RuleBasedNumberFormat 解释 CLDR 48 的规则文件，结果与 ICU 逐字对照过（差别写在 [`candidates.yaml`](candidates.yaml)）；`rule_set` 是不带 `%` 的规则集名，不给时用该语言的默认（`spellout-numbering`）；语言标签按 CLDR 的父区域找规则（`en-AU` 用 `en`，`pt-AO` 用 `pt-PT`，`zh-TW` 用 `zh-Hant`）。整数超出 ±(2^63-1) 报 `out_of_range`；小数末尾的 0 不读。读法是 ICU 的严格解析：整段文字都要是规则写得出的样子（大小写与空格都要对）。中文大写的写法在规定允许两种时取第一种，读的时候两种都认。日期的其他文字形式不在这里：日期的读写在 lexical，各历法的日期文字在 calendar。

### 数据包

| 数据包 | 来源 | 更新 |
| --- | --- | --- |
| `units` | cldr-json 48.0.0 的 `cldr-core`（`supplemental/units.json`，Unicode License v3）加上 `data/units_traditional.go` 的传统单位 | CLDR 每年两版；换版本时改 `data/units.go` 的版本号，`go run ./data/build fetch units data/units/sources`，再 `go run ./data/build build units data/units/sources dist`、`go run ./data/build list units dist https://github.com/ZhijieGears/quantity gear.yaml`，跑测试；在这个提交上打 `data/units/<版本>`，CI 发布 Release。CLDR 改正了上面两处错误时，构建报错提示去掉改正 |
| `spellout` | cldr-json 48.0.0 的 `cldr-rbnf`（RBNF 规则文件）、`cldr-core`（复数规则、父区域、likely subtags、记数系统）与 `cldr-numbers-full`（各区域的数字符号），Unicode License v3 | 与 `units` 一样跟 CLDR 换版本（fetch、build、list 都换成 `spellout`），跑测试（用例来自 ICU，换版本时用同一版 CLDR 的 ICU 重新对照），打 `data/spellout/<版本>`。|

`spellout` 整张发布（launchpad `docs/platform/gears.md` 3.3 节：不到 8 MB 的表不拆）：一个约 0.57 MB 的包，每行是一份规则文件、复数规则、数字符号、父区域或 likely subtags，按键（`rules/<区域>/<规则集组>`、`plural/<语言>/<种类>`、`symbols/<区域>`、`parent/<区域>`、`likely/<标签>`）精确索引。包读时映射，一次请求只读它的语言要的那几行；规则在某个区域第一次用到时编译，之后留着。没装这个包时报 `data_missing`（503）；CLDR 没有规则的语言只有 root 的规则（默认规则集报 `unsupported_locale`，`roman-upper` 这类照常）。

来源存档在 `data/<数据包>/sources/`，`sources.json` 记着网址、取回日期与 sha256。

CLDR 大约每半年发一版或一个点版本，两个包都带发布周期 `P6M`（`data/units.go` 的 `cldrUpdates`）：版本日期过了半年，`/healthz` 把它列为可能过期（仍回 200），提醒按上表换 CLDR 的版本。回答里不带数据的版本，所以也不带 `stale`。

### 由项目提供的表

ISO 4217 的代码表转载整张表要 ISO 书面许可，所以由项目提供（与 refcodes 的 ISO 3166、639 一样）；列与索引写在 [`gear.yaml`](gear.yaml) 的 `provided`。项目这样做出数据包，放进 `--data` 的目录：

| 表 | 怎样做 | 历史 |
| --- | --- | --- |
| `iso4217` | 项目的 CSV：`go run github.com/ZhijieGears/quantity/data/build@<版本> csv iso4217 <文件.csv> <目录>`，表头是 `valid_from,valid_to,code,numeric,minor_units,name`；`minor_units` 是小数位数，没有小数位的写 `N.A.`（与 ISO 的表一样） | 项目写进 CSV 的期间：ISO 的表一（现行）不写起止，表三（已停用）的停用年月写成 `valid_to`；小数位改过的币种，每段一行 |

没有 `units` 数据包时，`convertUnits` 与 `calculateQuantities` 报 `data_missing`（503），没有 `spellout` 时 `spellNumbers`、`readNumbers` 与 `describeSpellout` 也是；中文大写不用数据包。没有这张表时，`describeCurrencies`、`roundAmounts` 与 `convertCurrencies` 报 `data_missing`（503），其余操作照常。测试用 [`tests/data/iso4217.csv`](tests/data/iso4217.csv) 的几行示例构建它，`units` 与 `spellout` 从存档的来源构建；构建结果按构建读的输入（`data/`、`ops/spellout_key.go`、`tests/data/`、`gear.yaml`、`go.mod`、`go.sum`）的哈希缓存在用户缓存目录（`internal/buildcache`），输入没变的再跑不重建，变异检查改 `ops/` 时也不重建。

用例：修约、分摊、币种、单位与计算、中文大写的期望值由 [`tests/make/`](tests/make/) 生成——按契约与它引用的标准、法规另写的参照实现（`math/big` 的精确有理数，不调用 Gear 的代码），抄自公开示例的用例（GB/T 8170、ISO 80000-1、Java 的 `RoundingMode`、人民银行的票据填写规定、NIST SP 811 附录 B.9 的换算系数、德国联邦与黑森州选举官员按 Hare/Niemeyer 分配议席的算例、保加利亚与克罗地亚换用欧元时官方的换算与修约示例、ISO 4217 维护机构 SIX 公布的表一与表三）在生成时核对公开的结果，用例的 `source` 写出处，其余写 `reference`；`go run ./tests/make tests` 重新生成。数的文字读写的用例来自 ICU4J 78.3 的输出，另有美国 GPO Style Manual（2016）与西班牙皇家学院词典里的几个写法。

参照的输出存在 `tests/sources/`，每个文件一个参照、每个用例一条，由 `bench/reference/` 的程序写出（运行方法写在程序开头）；契约有意不同的逐条写明原因，列出的不同不再存在、没有对上用例或重复都报错：
- [`pint-calculate-quantities.json`](tests/sources/pint-calculate-quantities.json)：pint 0.26.2 的带单位计算（`calculate_pint.py`），`tests/make` 拿它与参照实现比。
- [`icu4j/spell-numbers.json`](tests/sources/icu4j/spell-numbers.json)、[`icu4j/read-numbers.json`](tests/sources/icu4j/read-numbers.json)：ICU4J 78.3 RuleBasedNumberFormat 的写法与严格读法（`Icu4jSpellout.java`），`sources_test.go` 拿它与 Gear 比。
- [`icu4j/convert-units.json`](tests/sources/icu4j/convert-units.json)：ICU4J 78.3 UnitsConverter 不修约的换算结果（`Icu4jUnits.java`），按 DECIMAL128 的末位误差比；CLDR 没有的传统单位 ICU 不认，跳过。
- [`java-bigdecimal/round-numbers.json`](tests/sources/java-bigdecimal/round-numbers.json)：Java 25 `BigDecimal` 的 `setScale` 与 `MathContext` 修约（`BigDecimalRound.java`）；Java 没有的 half_ceiling、half_floor 与按间隔修约跳过。

## 候选与选择

服务的需求：launchpad 在同一进程里调，用在单据的金额计算、导入与报表上，一次请求最多 1000 个值，要求与界面的一次往返相比可以忽略。

每个候选跑同一批用例（`bench/compare`，适配在 `bench/adapt/<候选>`），全部对的才有资格计时（launchpad `docs/platform/gears.md` 2.3 节）。八个部分都只有自己写的全部对，所以都用自己写的、按适配定，不计时；各候选过了多少、缺什么，以及以前量过的读数（`bench/results/` 里的几次，性能模式、两轮），写在 [`candidates.yaml`](candidates.yaml)。以前的读数里自己写的每个值都在 1 µs、1 KiB 以内，只有带单位的计算约 1.8 µs、1 KiB（一次请求 1000 个表达式约 2 ms）；那时 `spellout` 还按语言拆成包，改成一个映射的包以后没有重测。什么时候该复测：出现第二个全部对的候选，或自己写的热路径改了而要拿来比较时。

加载（`gearbench -load`，devkit v0.13.5，在 5a4bc18 量、性能模式，原始输出在 `bench/results/2026-12-06-5a4bc18/`，读数在 `candidates.yaml` 的 `load`）：启动时全部加载约 1.1 ms、堆 30 KB；`spellout` 还按语言拆成 330 个包时是约 17 ms、0.91 MB（每个包各建一份行的索引）。单个单位最多约 0.82 ms（`units`，建单位表，堆 14 KB）；`spellout` 约 0.1 ms、5 KB，其中约 4–5 KB 是 `encoding/json/v2` 第一次读包头（`datapack.Meta`）时建的类型缓存，整个进程只建一次，记在先加载的那个数据包上。

自己写的部分跟随的上游，与多久对照一次：
- 单位：CLDR 的 `units.json`（每年两个版本）；换版本时重新构建 `units`，构建会在 CLDR 改正日本的尺与金衡盎司时报错。传统单位的法定定义（`data/units_traditional.go` 写着每个的出处）没有定期的更新，各地修订度量衡法规时改。
- 数的文字读写：CLDR 的 RBNF 规则文件与 ICU4J 的 RuleBasedNumberFormat；CLDR 出新版本时重新构建 `spellout`，用同一版 CLDR 的 ICU 重新生成用例、全量对照。
- 修约：ISO 80000-1 与 GB/T 8170；分摊与按汇率换算：契约本身；币种：由项目提供的 ISO 4217 表。标准换版时补用例。
- 中文大写：人民银行《正确填写票据和结算凭证的基本规定》；规定修订时补用例。
- 带单位的计算：pint 当差分参照，pint 出新版本时重新跑 `bench/reference/calculate_pint.py` 比对；ICU 与 Java 换版本时同样重跑 `bench/reference/` 里对应的程序。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
