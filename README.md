# quantity

数、金额与带单位的量：修约、按比例分摊、币种与小数位、按汇率换算、单位换算与计算、数的文字读写与中文大写。每个操作收一批值（最多 1000 个），按顺序给出每个值的结果；处理不了的值在结果里带 `problem`，不是错误；错误只用于整个请求无法处理的情况。`problem` 的取值随操作增多，调用方遇到不认识的值，按“这个值处理不了”处理。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：[`tests/cases/`](tests/cases/)。
- Go：`github.com/ZhijieGears/quantity`；`quantity.New(dataDir, config)` 读数据包目录、实现生成的 `gen.Handler`，并给出它的加载单位（`*gearkit.Units`）；`quantity.Open(dataDir, config)` 给出 `http.Handler`。launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。
- 单独运行：`gear-quantity serve --data DIR` 加 `--socket PATH` 或 `--port N`，`--config FILE` 给配置；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。
- 加载单位：数据包 `iso4217`、`units`、`spellout-common` 与每个 `spellout-lang-<语言>`（各自连同从它读出的表），加上自己的表 `decimal`（大数的常数与 10 的幂）与 `chinese`（大写日期的读法）。默认都在启动时加载，配置的 `lazy` 列出第一次用到时才加载的（例如 `["spellout-lang-*"]`）。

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

单位是 CLDR 48 的单位标识（UTS #35 第 6 部分）：`meter`、`fluid-ounce-imperial`、`kilometer-per-hour`、`square-foot`，带 SI 与二进制前缀、`square`/`cubic`/`powN` 与 `per`。CLDR 没有的传统单位用地区后缀：市制 `chi-cn`（1/3 米）、`cun-cn`、`zhang-cn`、`li-cn`、`mu-cn`（2000/3 平方米）、`qing-cn`、`jin-cn`（0.5 千克）、`liang-cn`、`qian-cn`、`dan-cn`、`sheng-cn`、`dou-cn`；香港 `jin-hk`、`liang-hk`、`dan-hk`、`chi-hk`、`cun-hk`；台湾 `jin-tw`、`liang-tw`、`ping-tw`、`jia-tw`；日本 `tsubo-jp`、`monme-jp`、`kan-jp`、`kin-jp`（尺、寸、間、里用 CLDR 的 `shaku-length`、`sun`、`ken`、`ri-jp`）；韩国 `pyeong-kr`；美制与英制 `hundredweight`、`hundredweight-imperial`、`ton-imperial`、`pennyweight`、`pound-troy`、`peck`、`gill-imperial`。每个的来源写在 [`ops/units_traditional.go`](ops/units_traditional.go)。CLDR 48 的两处错误在构建时改正：日本的尺（`shaku_to_m`，CLDR 是 4/121 米，按 1891 年《度量衡法》是 10/33 米）与金衡盎司（`ounce-troy`，CLDR 是舍入过的 31.10348 克，按 NIST Handbook 44 是 31.1034768 克）。

数的文字读写照 ICU4J 78.3 的 RuleBasedNumberFormat 解释 CLDR 48 的规则文件，结果与 ICU 逐字对照过（差别写在 [`candidates.yaml`](candidates.yaml)）；`rule_set` 是不带 `%` 的规则集名，不给时用该语言的默认（`spellout-numbering`）；语言标签按 CLDR 的父区域找规则（`en-AU` 用 `en`，`pt-AO` 用 `pt-PT`，`zh-TW` 用 `zh-Hant`）。整数超出 ±(2^63-1) 报 `out_of_range`；小数末尾的 0 不读。读法是 ICU 的严格解析：整段文字都要是规则写得出的样子（大小写与空格都要对）。中文大写的写法在规定允许两种时取第一种，读的时候两种都认。日期的其他文字形式不在这里：日期的读写在 lexical，各历法的日期文字在 calendar。

### 数据包

| 数据包 | 来源 | 更新 |
| --- | --- | --- |
| `units` | cldr-json 48.0.0 的 `cldr-core`（`supplemental/units.json`，Unicode License v3）加上 `ops/units_traditional.go` 的传统单位 | CLDR 每年两版；换版本时改 `data/units.go` 的版本号，`go run ./data/build fetch units data/units/sources`，再 `go run ./data/build build units data/units/sources dist`、`go run ./data/build list units dist https://github.com/ZhijieGears/quantity gear.yaml`，跑测试；在这个提交上打 `data/units/<版本>`，CI 发布 Release。CLDR 改正了上面两处错误时，构建报错提示去掉改正 |
| `spellout` | cldr-json 48.0.0 的 `cldr-rbnf`（RBNF 规则文件）、`cldr-core`（复数规则、父区域、likely subtags、记数系统）与 `cldr-numbers-full`（各区域的数字符号），Unicode License v3 | 与 `units` 一样跟 CLDR 换版本（fetch、build、list 都换成 `spellout`），跑测试（用例来自 ICU，换版本时用同一版 CLDR 的 ICU 重新对照），打 `data/spellout/<版本>`。CLDR 的语言变了时，构建报错列出多出或缺少的语言，照着改 [`data/spellout_languages.go`](data/spellout_languages.go) |

`spellout` 按语言拆开（launchpad `docs/platform/gears.md` 3.3 节）：`spellout-common` 是 root（罗马、希伯来等记数法），每种语言一个 `spellout-lang-<语言>`，放这种语言各区域的规则文件、复数规则与数字符号，连同解析它的标签要的 likely subtags 与父区域，以及它的区域退到的别的语言的区域（CLDR 48 的 parentLocales：`nb`、`nn` 退到 `no`，`hi-Latn` 退到 `en-IN`）。CLDR 48 有 330 种语言，一种语言的包 1–62 KB（`ru` 最大），全部约 0.9 MB。一次请求只打开它的语言的包：清单列了而没装的语言报 `data_missing`（503），清单里没有的语言只有 root 的规则（默认规则集报 `unsupported_locale`，`roman-upper` 这类照常）。

来源存档在 `data/<数据包>/sources/`，`sources.json` 记着网址、取回日期与 sha256。

### 由项目提供的表

ISO 4217 的代码表转载整张表要 ISO 书面许可，所以由项目提供（与 refcodes 的 ISO 3166、639 一样）；列与索引写在 [`gear.yaml`](gear.yaml) 的 `provided`。项目这样做出数据包，放进 `--data` 的目录：

| 表 | 怎样做 | 历史 |
| --- | --- | --- |
| `iso4217` | 项目的 CSV：`go run github.com/ZhijieGears/quantity/data/build@<版本> csv iso4217 <文件.csv> <目录>`，表头是 `valid_from,valid_to,code,numeric,minor_units,name`；`minor_units` 是小数位数，没有小数位的写 `N.A.`（与 ISO 的表一样） | 项目写进 CSV 的期间：ISO 的表一（现行）不写起止，表三（已停用）的停用年月写成 `valid_to`；小数位改过的币种，每段一行 |

没有 `units` 数据包时，`convertUnits` 与 `calculateQuantities` 报 `data_missing`（503），没有 `spellout` 时 `spellNumbers`、`readNumbers` 与 `describeSpellout` 也是；中文大写不用数据包。没有这张表时，`describeCurrencies`、`roundAmounts` 与 `convertCurrencies` 报 `data_missing`（503），其余操作照常。测试用 [`tests/data/iso4217.csv`](tests/data/iso4217.csv) 的几行示例现场构建。

## 性能目标

服务的需求：launchpad 在同一进程里调，用在单据的金额计算、导入与报表上，一次请求最多 1000 个值，要求与界面的一次往返相比可以忽略。

- 每个值的耗时 1 µs 以内（分摊按每个份额算），一次 1000 个值的请求 1 ms 以内；
- 每个值分配的内存 1 KiB 以内。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`。对比程序在 [`bench/`](bench/)（单独的模块，候选库不进这个 Gear 的依赖）；每个候选从用例的原始值开始计时，库不支持的修约方式或方法直接返回、算作不对。

量过两次，都是两轮、性能模式：第一次在 `9eaf5b7`（`bench/results/2026-12-05-9eaf5b7/`，别的程序占约 1.1 核），改了常驻内存与分配后在 `f3f0652` 再量（`bench/results/2026-12-05-f3f0652/`，约 1.3 核）。下面的耗时先写第二次的两轮，括号里是第一次。六个部分都只有自己写的全部用例都对，都用自己写的；每个值的耗时都在 1 µs 以内，分配都在 1 KiB 以内。

- 数值修约：169/169（shopspring/decimal 141、apd 162、govalues/decimal 88，缺修约方式或位数）；272、270 ns（277、271），shopspring 慢约 1.4 倍，apd 慢约 8.6 倍，govalues 快约 1.6 倍但只对一半。
- 单位换算：122/122（martinlindhe/unit 42、go-units 22，都是 float64，没有传统单位）；879、866 ns（1601、1591），分配 368 B（948 B）：同量纲、不带偏移的换算合成一个分数只约分一次。martinlindhe 快约 5 倍，但只对三分之一；go-units 慢约 24 倍。
- 数字的读法：2104/2104（number-to-words 156、num2words 27，只有少数语言的整数）；558、553 ns（530、528，在波动之内）。
- 按比例分摊：8/8（bojanz/currency 6、go-money 5，只有 in_order）；719、711 ns（1533、1499），分配 451 B（1275 B）：金额放得进 64 位时用 uint64 算。bojanz 快约 1.3 倍。
- 按币种的小数位舍入：11/11（bojanz/currency 7，小数位是 CLDR 的）；420、431 ns（516、514），bojanz 快约 1.4 倍。
- 按汇率换算：10/10（bojanz/currency 6）；626、627 ns（780、781），bojanz 快约 1.4 倍。

常驻内存（整个 Gear 的 footprint，跑过全部部分的全部用例）：3.97、3.95 MB（第一次 20.6 MB：全部规则文本一开始就读进来，一份规则文件按不同的数字符号与复数规则编译多次）。现在规则文件、复数规则与数字符号在某个语言第一次用到时才从数据包读出、编译，每份规则文件只编译一次；单位也在第一次用到时才建。只用一种语言时多几十 KB（en）到约 240 KB（ru，规则最多的语言之一；按编译前后的堆读数）；3.97 MB 是 90 种语言的 129 份规则文件全部编译过的情形（按堆剖析，其中约 2.9 MB 是编译好的规则）。与 lexical 的 collation、dates 一样，全部语言都建过的情形只记下、不算超出“包文件 2 倍”的目标：那些规则只在有人用到那种语言时才建。

这些读数量在 `spellout` 按语言拆开之前（f3f0652）：拆开只改了从哪个包读规则，编译与计算没变，没有重测（launchpad `docs/platform/gears.md` 2.3 节“什么时候量”）。六个部分都已足够强（`candidates.yaml` 的 `strong`），复查时不再找新候选。

中文大写与带单位的计算在 `6aab235` 量（`bench/results/2026-12-05-6aab235/`，两轮、性能模式，别的程序占约 3.6 核，差别远在这之外）：

- 中文大写金额与票据日期：80/80（MouXiaoJun/cny 18，只写金额）；715、808 ns，分配 187 B。在 MouXiaoJun/cny 写对的 18 个用例上它 803–820 ns，自己写的 871–894 ns，快约 8%，每个值只差几十纳秒。
- 带单位的计算：24/24，没有别的候选不明显落后，差分参照是 pint（22/24 一致，另两个是定义不同，见 `candidates.yaml`）；每个表达式 1795、1855 ns，分配 1034 B，超过上面“每个值 1 µs、1 KiB”的目标：一个表达式要解析，再做几次换算与运算，按一次请求 1000 个表达式算约 2 ms。

这一次起常驻内存的程序也跑这两部分的用例：5.35 MB（之前六个部分的 3.97 MB 没有它们，旧的读数没有重测）。

加载（`gearbench -load`，启动时加载）：装上的全部单位约 17 ms、0.91 MB 堆，其中 330 个语言包各建一份行的索引；一个单位最多约 0.7 ms（`units`，建单位表），一个语言包约 0.1 ms。读数在 `candidates.yaml` 的 `load`。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
