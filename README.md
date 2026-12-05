# quantity

数、金额与带单位的量：修约、按比例分摊、币种与小数位、按汇率换算。每个操作收一批值（最多 1000 个），按顺序给出每个值的结果；处理不了的值在结果里带 `problem`，不是错误；错误只用于整个请求无法处理的情况。`problem` 的取值随操作增多，调用方遇到不认识的值，按“这个值处理不了”处理。

- 契约：[`contract/openapi.yaml`](contract/openapi.yaml)；清单：[`gear.yaml`](gear.yaml)。
- 各语言的实现都要通过的用例：[`tests/cases/`](tests/cases/)。
- Go：`github.com/ZhijieGears/quantity`；`quantity.New(dataDir)` 读数据包目录、实现生成的 `gen.Handler`（`quantity.Open(dataDir)` 给出 `http.Handler`），launchpad 在进程内直接调，远程调用用 `gen.Client`，签名相同。
- 单独运行：`gear-quantity serve --data DIR` 加 `--socket PATH` 或 `--port N`；`/healthz`、`/manifest` 与 `Gear-Timeout` 头来自 [gearkit](https://github.com/ZhijieGears/gearkit)。

| 操作 | 做什么 |
| --- | --- |
| `roundNumbers` | 修约到小数位、有效数字或修约间隔（0.05、0.5、0.2、1000） |
| `allocateAmounts` | 按权重分摊总数，份额之和恰好等于总数，四种尾差处理 |
| `describeCurrencies` | 按日期查 ISO 4217 的币种：状态、数字代码、名称、小数位 |
| `roundAmounts` | 金额按币种那一天的小数位修约 |
| `convertCurrencies` | 按调用方给的汇率换算，修约到目标币种的小数位；Gear 不取汇率 |

数一律是十进制字符串，不用二进制浮点：可带符号、小数点与指数（`-12.50`、`1.25E-3`），指数超出 ±1000 报 `out_of_range`；结果不带指数，零不带负号。修约在精确值上做，九种方式（`half_even` 是 ISO 80000-1 附录 B 的规则 A、GB/T 8170 的四舍六入五成双；`half_up` 是规则 B、四舍五入，负数按绝对值）；0.5 与 0.2 单位修约照 GB/T 8170 3.3 节，即修约间隔 0.5、0.2（或 5、20……）。

功能目录分给这个 Gear 的功能：

- 数字、金额与日期的文字形式：按语言读写（例如中文大写、英文的 words）与解析
- 单位换算（含各地的传统单位）与带单位的计算
- 数值修约规则：四舍五入、四舍六入五成双等（ISO 80000-1 与各国标准）
- 按比例分摊与尾差处理
- 币种与精度（ISO 4217）；按给定汇率换算（汇率由 launchpad 传入）

每个功能做到了哪一步、依据哪些标准与法规、比过哪些候选、选了哪个：[`candidates.yaml`](candidates.yaml)。

### 由项目提供的表

ISO 4217 的代码表转载整张表要 ISO 书面许可，所以由项目提供（与 refcodes 的 ISO 3166、639 一样）；列与索引写在 [`gear.yaml`](gear.yaml) 的 `provided`。项目这样做出数据包，放进 `--data` 的目录：

| 表 | 怎样做 | 历史 |
| --- | --- | --- |
| `iso4217` | 项目的 CSV：`go run github.com/ZhijieGears/quantity/data/build@<版本> csv iso4217 <文件.csv> <目录>`，表头是 `valid_from,valid_to,code,numeric,minor_units,name`；`minor_units` 是小数位数，没有小数位的写 `N.A.`（与 ISO 的表一样） | 项目写进 CSV 的期间：ISO 的表一（现行）不写起止，表三（已停用）的停用年月写成 `valid_to`；小数位改过的币种，每段一行 |

没有这张表时，`describeCurrencies`、`roundAmounts` 与 `convertCurrencies` 报 `data_missing`（503），其余操作照常。测试用 [`tests/data/iso4217.csv`](tests/data/iso4217.csv) 的几行示例现场构建。

## 性能目标

服务的需求：launchpad 在同一进程里调，用在单据的金额计算、导入与报表上，一次请求最多 1000 个值，要求与界面的一次往返相比可以忽略。

- 每个值的耗时 1 µs 以内（分摊按每个份额算），一次 1000 个值的请求 1 ms 以内；
- 每个值分配的内存 1 KiB 以内。

## 候选与选择

用 devkit 的 `gearbench` 量（用法与 `bench/` 的约定见 devkit 的 README），原始输出在 `bench/results/`。对比程序在 [`bench/`](bench/)（单独的模块，候选库不进这个 Gear 的依赖）；每个候选从用例的原始值开始计时，库不支持的修约方式或方法直接返回、算作不对。

## 版本

Go 1.27.4。

## 许可证

Apache-2.0。
