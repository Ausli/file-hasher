# 开发与实现细节

> **一句话总结**：在 amd64 上，翻译自 OpenSSL 4.1.1 的 AVX2 SHA-2 汇编比 Go 标准库快约 10–19%，与 OpenSSL 4.1.1 AVX2 基本持平（约 ±2%）；带 SHA-NI 的 CPU 上 SHA-224/256 让位给 Go 标准库的硬件指令（1.5–2 GB/s）。

面向想了解内部实现、跑测试或参与开发的读者；一般使用请看 [README](../README.md)，完整用法见 [USAGE.md](USAGE.md)。

## 目录

[性能](#性能) · [项目结构](#项目结构) · [工作原理](#工作原理) · [环境变量](#环境变量) · [开发与测试](#开发与测试) · [持续集成（CI）](#持续集成ci) · [许可证与第三方代码](#许可证与第三方代码)

## 性能

### 1. 单核纯内存吞吐（对照 OpenSSL 4.1.1）

i5-9300H（4 核，无 SHA-NI），32 MiB 内存数据，受频率/温度影响；SHA384/SHA512 为多轮 ABCCBA 配对中位数，其余为单次最好值：

| 算法 | 翻译版 AVX2 | Go 标准库 | OpenSSL 4.1.1（AVX2，仅作对照） | 备注 |
|---|---|---|---|---|
| SHA224 | ~460 MB/s | ~390 MB/s | ~450 MB/s | — |
| SHA256 | ~440 MB/s | ~405 MB/s | ~447 MB/s | 与 OpenSSL AVX2 同档（CI 配对见下表） |
| SHA384 | ~650 MB/s | ~553 MB/s | ~653 MB/s | 与 SHA512 基本一致；比标准库快约 18–19%，与 OpenSSL 相差约 1.5% |
| SHA512 | ~641 MB/s | ~539 MB/s | ~650 MB/s | 与 SHA384 基本一致；比标准库快约 18–19%，与 OpenSSL 相差约 1.5% |

CI 配对实测（GitHub Actions Linux runner；同机 ABCCBA 正逆序配对，正值 = 本项目更快）。**2027-01 前的历史数据（当时 Ubuntu runner 自带 OpenSSL 3.5.5）**：

| CPU | SHA-256 AVX2 | SHA-384 | SHA-512 | MD5（Go 标准库） |
|---|---|---|---|---|
| Intel Xeon 8573C / 6975P-C | 约 ±1%（多数持平） | 约 ±1% | 约 ±1%（−0.8% ~ +0.1%） | −0.5% ~ −1.8% |
| AMD EPYC 7763（Zen 3） | +1.22% ~ +1.88% | +1.75% ~ +1.85% | +1.75% ~ +1.85% | −0.9% ~ −1.0% |
| AMD EPYC 9V45 / 9V74（Zen 4） | +0.5% ~ +2.1% | +0.3% ~ +1.1% | +0.2% ~ +1.1% | −0.9% ~ −1.0% |

2027-01 起 `bench-compare.yml` 改为从源码构建 `openssl_version` 指定版本（默认 4.1.1，与汇编上游一致）。EPYC 7763 对比 OpenSSL 4.1.1 实测：SHA-256 −0.4%、SHA-384 −1.8%、SHA-512 −1.8%、MD5 −1.0%（OpenSSL 4.1.1 的 SHA-384/512 比 3.5.5 快约 2 个百分点，结论以同版本对比为准，README 表格由该次 4.1.1 运行生成）。

> **注**：
> - CI 的 Linux runner 均带 SHA-NI，生产路径的 SHA-256 走 Go 标准库（约 1.36–2.02 GB/s）；表中 SHA-256 列仅作 AVX2 同组对照，实际主力仍走 AVX2 的主要是 SHA-384 / SHA-512。
> - 整体应理解为**与 OpenSSL AVX2 同一档位**：历史 3.5.5 基线下 Zen 3/4 的 +0.2% ~ +2.1% 来自原版内核上的布局微调（64B 窗口对齐、`disp8` 缩短指令、去死跳、`PCALIGN $32`）且混有跨进程测量偏移；4.1.1 基线见上段。完整数据与单变量实验见 [OPTIMIZATION-STATUS.md](OPTIMIZATION-STATUS.md) §3.1。

<details>
<summary>实现细节：SHA-256 / SHA-512 AVX2 汇编翻译与 PCALIGN 对齐（点击展开）</summary>

<br>

- SHA-256 压缩函数（`internal/hashing/sha256_openssl_avx2_amd64.s`）逐指令翻译自 OpenSSL 4.1.1 的 `sha256_block_data_order_avx2`（tag `openssl-4.1.1`，`crypto/sha/asm/sha512-x86_64.pl` 以 `linux64` flavour 生成；生成命令与原始汇编 SHA-256 见 `NOTICE`，Apache-2.0）：BMI2 `RORX` 循环移位、BMI1 `ANDN` 算 Ch、`LEA` 三操作数加法、Σ0(a) 跨轮流水；消息调度一次处理两个连续块（YMM 高低 128 位各一块），与第一块轮函数交错发射；热循环 16 轮为一轮，适配 uop cache
- SHA-512 压缩函数（`internal/hashing/sha512_openssl_avx2_amd64.s`）逐指令翻译自 OpenSSL 4.1.1 的 `sha512_block_data_order_avx2`（同一个生成脚本；生成命令与原始汇编 SHA-256 见 `NOTICE`）：80 轮 64 位轮函数 + AVX2 消息调度（YMM 同时算相邻两个 128 字节块），同样用 BMI2 `RORXQ` / BMI1 `ANDNQ` / `LEAQ` 三操作数加法；固定 Go 栈帧配合动态 64 字节对齐的虚拟窗口指针与 +256 偏置，循环结构保持 OpenSSL 原样；SHA384 复用同一压缩函数（不同 IV、截断输出）。SHA384/SHA512 实测性能基本一致，均比标准库 AVX2 快约 18–19%，与 OpenSSL AVX2 相差约 1.5%（主要是代码对齐/Go 调用开销；曾实验过热循环入口 `PCALIGN` 对齐，在 Intel 本机反而略慢且历史数据显示 AMD 上方向相反，故未整体采用；P3 仅在会跨 32 字节边界的循环头 / 条件跳转前加 `PCALIGN $32` 做 JCC Erratum 收尾，本机 ABCCBA 无回退，见 OPTIMIZATION-STATUS.md §5.3）。CI 配对实测：OpenSSL 4.1.1（EPYC 7763）下 SHA-256 −0.4%、SHA-384 −1.8%、SHA-512 −1.8%、MD5 −1.0%；历史 OpenSSL 3.5.5 数据（Intel Xeon 约 ±1%；Zen 3/4 +0.2% ~ +2.1%；MD5 −0.5% ~ −1.8%）仅作归档参考。完整实验记录、基准数据与待办见 [OPTIMIZATION-STATUS.md](OPTIMIZATION-STATUS.md)

</details>

### 2. 端到端文件耗时

256 MB 文件，默认三算法（MD5 + SHA256 + SHA512），i5-9300H（4 核，无 SHA-NI）端到端约 0.69–0.80 s（受 CPU 频率/温度影响较大）；纯 Go+AVX2 路径与之前的 OpenSSL / 混合引擎实测差距在 ±3% 以内。

- MD5 / SHA-1 / SHA-2 的单条消息是 Merkle–Damgård 串行链，SHA-3 的海绵结构同样串行，**单个文件的同一个算法无法拆到多核**；能并行的只有不同算法，所以总耗时 ≈ 最慢那个算法（通常是无 SHA-NI 时的 SHA-256 或 SHA-512）的单核速度
- BLAKE3 已作为扩展算法提供（正常构建用 lukechampine.com/blake3 v1.5.3 的 AVX2/AVX-512/NEON 汇编；`-tags purego` 用内置的同源纯 Go 子集；摘要与标准 SHA-2 不兼容，不加入默认列表）；批量多文件时由 `-g`/`-c` 按文件级 worker 并行（默认 min(CPU核数, 8)）

### 3. 运行时调度策略

amd64 且 CPU 支持 AVX2+BMI1+BMI2（操作系统保存了 YMM 状态）时，SHA-224/256/384/512 走翻译自 OpenSSL 4.1.1 的 AVX2 汇编，比 Go 标准库快约 10–20%；若 CPU 带 SHA-NI，SHA-224/256 让位给 Go 标准库的 SHA-NI 汇编（1.5–2 GB/s）。其余情况——MD5、SHA-1、SHA-3（`crypto/sha3`）、CRC32，以及非 amd64、不支持 AVX2 的 CPU 或 `-tags purego` 构建——一律走 Go 标准库；BLAKE3 正常构建使用 `lukechampine.com/blake3` v1.5.3（按 CPU 特性选择 AVX2/AVX-512/NEON 汇编），`-tags purego` 改用内置的同源纯 Go 子集（`internal/blake3`），不编译上游模块、任何汇编与 `cpuid`。

| 平台 / CPU 特性 | SHA224 / SHA256 | SHA384 / SHA512 | 说明 |
| :--- | :--- | :--- | :--- |
| amd64 + AVX2 + BMI1 + BMI2（无 SHA-NI） | 翻译版 AVX2 汇编 | 翻译版 AVX2 汇编 | 需操作系统保存 YMM 状态；比 Go 标准库快约 10–20% |
| amd64 + SHA-NI（Intel Ice Lake 及以后大核 / AMD Zen 及以后） | Go 标准库的 SHA-NI 汇编（1.5–2 GB/s） | 翻译版 AVX2 汇编 | 有 SHA-NI 时 SHA224/SHA256 让位给标准库（Go 标准库的 SHA512 也只有 AVX2 路径） |
| amd64 + Intel SHA-512 扩展（`vsha512rnds2/msg1/msg2`） | 有 SHA-NI 时走标准库，否则 AVX2 汇编 | 翻译版 AVX2 汇编（约 650 MB/s） | 不再使用外部 OpenSSL DLL，不再有 OpenSSL 的硬件加速路径 |
| Apple Silicon（arm64） | Go 标准库（硬件 SHA-2 指令，可达 1.5–2 GB/s） | Go 标准库 | 非 amd64，不编译 AVX2 汇编 |
| 所有平台（SHA-3） | Go 标准库 `crypto/sha3` | Go 标准库 `crypto/sha3` | SHA3-224/256/384/512 不参与 AVX2 调度，固定走 Go 标准库 |
| 所有平台（BLAKE3） | 正常：lukechampine.com/blake3（AVX2/AVX-512/NEON）；`-tags purego`：内置纯 Go 子集 | 同左 | 不参与本项目的 AVX2 SHA-2 调度；`-tags purego` 不编译上游模块、任何汇编与 `cpuid` |
| 其他平台（非 amd64、不支持 AVX2 的 amd64、`-tags purego`） | Go 标准库 | Go 标准库 | MD5 / SHA-1 / SHA-3 / CRC32 一律走 Go 标准库；BLAKE3 走通用纯 Go |

零外部 C 库 / OpenSSL DLL 依赖，Windows、Linux、macOS 行为一致。第三方 Go 模块为 `lukechampine.com/blake3` v1.5.3（MIT，仅正常构建）及其间接依赖 `github.com/klauspost/cpuid/v2` v2.0.9（MIT，仅正常构建的 BLAKE3 CPU 检测）；`-tags purego` 只编译内置的同源纯 Go 子集 `internal/blake3`（改动见 `internal/blake3/UPSTREAM.md`），不编译上述模块。

### 4. 多文件批量与 OpenHashTab 对比（含理论上界）

测试环境：i5-9300H（4 核 8 线程，无 SHA-NI）、32 GB 内存、Windows、Go 1.27.5；对比 OpenHashTab `HashEngineBenchmark`（commit `2a44515`，LLVM 23.1.3 + NASM 2.16.03 构建）。数据均为热缓存：many = 256 × 4 MiB（1 GiB），small = 2048 × 128 KiB（256 MiB）；OpenHashTab 与 file-hasher 交替执行 7 轮取中位数。表中 `internal` 为引擎/CLI 自报耗时折算吞吐（不含进程启动约 50 ms），单位为 MB/s。

**理论上界口径**：同机同实现、同算法组合的**纯内存哈希极限**（32 MiB 缓冲多轮测量取最好值；忽略 I/O、系统调用、调度、清单输出与进程启动；自动化探针见 `tools/benchcompare/upperbound`）。单核纯哈希：MD5 771.8、SHA-256 445.4、SHA-512 661.8 MB/s，三算法串行 197.0 MB/s（与调和公式 `1/(1/771.8+1/445.4+1/661.8)=197.1` 一致）；8 线程纯哈希：SHA-256 **1829.9 MB/s**、三算法 **866.6 MB/s**，即多文件场景的理论上界。单文件 1 GiB 受单线程 SHA-256 限制，上界取 445.4 MB/s。（按 4 物理核 × 单核算是 1781.6 / 788 MB/s；SHA-256 差异在频率噪声内，三算法因 MD5 受超线程增益约 10%；把 8 逻辑线程按单核线性外推得到的 3563 / 1576 MB/s 因超线程共享执行单元而不可达，不作实用上界。）

| 场景 | 理论上界 | 优化前 `b14ea91` | 优化后 `24c0166` | OpenHashTab | 优化后/上界 |
|---|---:|---:|---:|---:|---:|
| many · SHA-256 `-g` | 1829.9 | 1204.7 (65.8%) | 1678.7 (91.7%) | 1420.2 (77.6%) | 91.7% |
| many · 三算法 `-g` | 866.6 | 620.6 (71.6%) | 800.0 (92.3%) | 702.0 (81.0%) | 92.3% |
| many · 三算法 `-c` | 866.6 | 706.2 (81.5%) | 853.3 (98.5%) | 739.3 (85.3%) | 98.5% |
| small · SHA-256 `-g` | 1829.9 | 775.8 (42.4%) | 1113.0 (60.8%) | 1097.5 (60.0%) | 60.8% |
| small · 三算法 `-g` | 866.6 | 512.0 (59.1%) | 691.9 (79.8%) | 623.4 (71.9%) | 79.8% |
| small · 三算法 `-c` | 866.6 | 502.0 (57.9%) | 568.9 (65.6%) | 600.5 (69.3%) | 65.6% |

单文件 1 GiB 参考（理论上界 445.4 MB/s）：SHA-256 为 439.5（98.7%，OpenHashTab 383.3 / 86.1%）；三算法 408.0（91.6%，OpenHashTab 353.9 / 79.5%）。

> 注：
> - 小文件仍离纯哈希上界有距离，主因是每文件固定开销：单核微基准 `open+read(128 KiB)+close` 约 85 µs/文件，2048 文件约 174 ms 单核 CPU 时间，另加调度与清单格式化；OpenHashTab 小文件同样只有 60%–72% 上界。
> - 小文件两轮波动较大：另一轮 small SHA-256 `-g` 为 1347.4（73.6%）、small 三算法 `-c` 为 624.4（72.0%）；上表取最后一轮完整结果。
> - 优化内容包括批量共享读缓冲池、小文件内联计算（≤256 KiB 单块）与 Windows 目录项大小免逐文件 stat；小文件 `wall`（含进程启动）为 OpenHashTab 的 82%–96%，`internal` 基本追平或反超。
> - README 的版本性能表由 `bench-compare.yml` 生成：每行给出相对点估计、独立的 95% CI 列（单次运行内逐轮配对 bootstrap）与不显著标记（`≈`）；CI 只反映本次运行的采样波动。v1.5.0 的三次独立 workflow 运行（当时默认 5 轮；Linux：EPYC 9V74 ×2、EPYC 7763；Windows：Xeon 8573C、EPYC 7763 ×2）显示：同 CPU 两次运行的同场景比值差约 0.5–8.5 个百分点，跨 CPU 的端到端比值可差 16–20 个百分点，核心哈希 SHA-384/512 在 Zen 3 与 Zen 4 间差约 3 个百分点——比值依赖 CPU 微架构与虚拟化拓扑，必须按表题标注的 CPU 解读，不能当作跨硬件常数；需要交叉验证时可顺序多次触发 workflow，对比同一场景在不同 CPU 上的结果。

## 项目结构

```text
file-hasher/
├── main.go / app.go          CLI 入口与单文件流程编排（参数 → 菜单/帮助/调用 flow → 输出）
├── cli.go                    帮助文本与 CLI 参数解析包装
├── batch.go                  CLI 多文件生成/校验模式（-g/-c）的输出与退出码
├── output.go                 终端输出格式化（样式走 platform.Style）
├── progress.go               终端进度条（仅真实控制台绘制）
├── internal/
│   ├── cliargs/              命令行参数解析（CLI 严格模式 / GUI 宽松模式共用）
│   ├── flow/                 唯一高层接口：并发读剪贴板 + 主计算 → 补算/裸哈希依次匹配 → 结构化 Outcome（CLI 与 GUI 共用）
│   ├── checksum/             校验清单解析/格式化（GNU sha256sum 与 BSD/OpenSSL 标签格式）、多文件生成与校验编排
│   ├── compute/              计算管线：单读线程 + 每算法工作线程 + 读缓冲池（flow 底层，一次读盘多算法并行）
│   ├── hashing/              算法注册表、Go 标准库适配（含 SHA-3）、BLAKE3 适配、翻译版 AVX2 SHA-2 汇编、CPU 特性检测、摘要状态机
│   ├── blake3/               lukechampine.com/blake3 v1.5.3 的纯 Go 子集（仅 -tags purego 构建使用；见 UPSTREAM.md）
│   ├── clipboard/            剪贴板文本解析、核对判定（Compare）与匹配调度（Matcher）
│   ├── format/               展示层共用格式化（文件大小）
│   ├── benchutil/            基准辅助（随机文件生成、页缓存驱逐；benchsha256 基准共用）
│   └── platform/             终端/控制台、等待按键、剪贴板读写、Windows 右键菜单（不依赖其它内部包）
├── gui/                      Windows 图形界面壳（Win32 GDI 自绘，windowsgui 子系统；只负责窗口/绘制/交互/复制，不做计算；非 Windows 为空 main）
├── docs/                     文档与 README 界面截图（USAGE.md、USAGE.en.md、DEVELOPMENT.md、benchmarks/、gui.png、gui-dark.png）
│   └── benchmarks/           各版本 README 性能表数据（v1.5.0.json 等，由 tools/benchtable 渲染）
├── README.md / README.en.md  项目主页（中 / 英文，链接到 USAGE / DEVELOPMENT）
└── tools/                    genbench/ 基准变体汇编生成器；benchtable/ 报告解析与 README 表格渲染；benchcompare/ OpenHashTab 对比脚本与 upperbound 纯内存理论上界探针
```

依赖方向：main / gui（仅 Windows）→ internal/*；
flow → compute / clipboard / hashing；checksum → compute / hashing；compute → hashing；clipboard → hashing（只用到算法名归一化与长度映射）；
platform 不依赖其它内部包（右键菜单的算法列表由调用方传入），cliargs → hashing（只用到算法列表归一化）。

分工边界（入口壳只依赖接口，不拥有计算）：
- CLI（根目录 package main）：只做参数解析调用、终端渲染（output.go / batch.go）、进度条、菜单/暂停与退出码；不实现算法计算、剪贴板解析或匹配判定。
- GUI（gui/）：只做 Windows 窗口/GDI 绘制/主题布局/交互/复制与启动参数适配；不读取剪贴板、不合并算法、不判断匹配，只把 `flow.Outcome` 的 `Rows` 与 `ClipboardReport` 映射成窗口内容。
- 应用服务层 internal/flow：唯一高层接口 `Run(Options) (Outcome, error)`，统一编排主计算、并发剪贴板读取/解析、补算/裸哈希依次匹配，返回结构化结果（`Rows` 展示行、`ClipboardReport` 核对状态、`Failed` 失败轮算法）。CLI 与 GUI 的行为差异只允许在展示层。
- 计算引擎 internal/{hashing,compute,clipboard,checksum}：纯算法、读盘管线、解析与比对，不含界面概念。
- 适配层 internal/{cliargs,format,platform}：参数、展示格式化、OS 交互。

## 工作原理

1. `compute.File` 启动一个读线程 + 每个算法一个工作线程；读线程每读满一块（默认 4 MB）就把同一份数据发给所有工作线程，再读下一块（通道容量 2，内存有界），读盘与计算重叠；读缓冲循环复用（默认 4 块，引用计数归零后还给缓冲池），并按已知的 `fileSize` 裁剪（小文件块大小不超过文件大小、块数按需减少，避免白分配/清零 16 MB）。命令行版与 GUI 共用这条管线（GUI 通过可选的 `Progress` 回调驱动进度条）
2. 每个工作线程用各自的哈希实例（AVX2 SHA-2、Go 标准库 SHA-3/MD5/SHA-1/CRC32 或 BLAKE3 库）增量更新，结束后输出大写十六进制
3. 剪贴板文本用 O(n) 手写扫描（不用正则，避免超长/病态文本下的性能塌方）识别出 `(算法, 哈希)` 候选，与计算结果按算法比对（不区分大小写）；剪贴板读取/解析与哈希计算并发；常规摘要按 32..128 位十六进制解析，裸十六进制候选携带同长度算法列表（按常见度 SHA-2 → SHA-3 → BLAKE3），先比对已算结果，未命中由 `clipboard.Matcher` 按常见度每轮推进一个候选算法补算（同轮多个候选合并为一次读盘并行计算），命中即停；带前缀但未计算的算法（如 `sha1:xxxx`）在计算完成后于页缓存上直接补算；CRC32 等短摘要只接受带算法前缀且长度恰好的 8 位十六进制（裸 8 位不识别，避免误报）；主计算与补算/依次匹配的轮次编排、剪贴板读取/解析及核对状态统一由 `internal/flow` 完成并返回结构化 `Outcome`（`Rows` 展示行、`ClipboardReport`）；CLI 与 GUI 只通过 `OnRound`/`OnProgress` 回调更新进度条/阶段文字并渲染 `Outcome`，不各自判断匹配；一致的算法在输出时整行高亮
4. 多文件校验清单模式（CLI `-g` / `-c`）由 `internal/checksum` 编排：`-g` 递归展开文件（不跟随目录内符号链接，排除 `-o` 输出文件自身，目录遍历在 Windows 上直接用 `DirEntry.Info` 取文件大小省掉逐文件 stat），按文件级 worker 调用 `compute.File`（同一文件一次读取并行计算 `-a` 指定的一个或多个算法，默认 SHA256；≤256 KiB 且单块内的小文件在 worker 内同步读取并串行计算全部算法，批量任务共享按大小分档复用的读缓冲池以消除每文件缓冲分配/GC），同一文件的清单行按算法顺序逐行输出，长度可推断算法的清单行写 GNU `sha256sum` 格式，SHA3/BLAKE3 等写 `ALGO (path) = hex` 标签格式；`-c` 解析 GNU/BSD 标签清单（UTF-8/UTF-16 BOM），相对路径相对清单所在目录解析，同一文件的多条校验项合并算法一次计算；生成与校验都在单进程内完成（避免每文件重复进程启动与 Windows 上 Go 本地时区懒加载的 ~30ms 固定开销），`-j` 控制文件级并发（默认 min(CPU核数, 8)），退出码 0/1 便于脚本判断

## 环境变量

| 变量 | 作用 |
|---|---|
| `HASH_DEBUG=1` | 在 stderr 打印实际使用的引擎（Go 标准库 + 哪些算法走 AVX2 汇编） |

## 开发与测试

```bash
go vet ./...
go test ./... -v

# 只跑汇编层对抗性安全测试（静态审计 / 保护页 / 抢占+GC 压力 / 零分配 / 随机差分）
go test -run 'TestASM' -v ./internal/hashing

# 竞态检测
go test -race ./...

# purego 回退路径（不编译任何汇编；BLAKE3 走通用纯 Go，且不依赖 cpuid）
go test -tags purego ./...
```

<details>
<summary>基准：重新生成基准变体汇编与本地配对基准（点击展开）</summary>

<br>

```bash
# 重新生成基准变体汇编（仅 benchsha256 标签编译，用于 CI 同机配对对比；
# CI 的 test-unix（ubuntu-latest）会重跑本命令并 git diff --exit-code 校验生成器与产物一致）
go run ./tools/genbench

# 编译 OpenSSL 参考实现（源码随 bench/ 移至 compare-baselines 分支；算法参数 sha256|sha384|sha512|md5，
# 也可设 OPENSSL_ia32cap=":~0x20000000" 让 SHA-256 走 AVX2 路径）
git fetch origin compare-baselines
git show origin/compare-baselines:bench/openssl_bench.c > openssl_bench.c
gcc -O2 -o openssl_bench openssl_bench.c -lcrypto

# 本地跑配对基准（SHA-256：生成器变体/生产 AVX2/标准库；SHA-384/SHA-512/MD5：生产/标准库；
# 设置 BENCH_OPENSSL_BIN="$PWD/openssl_bench" 可加 OpenSSL 子进程，ABCCBA 配对 25 轮）
go test -tags benchsha256 -run 'TestBench(SHA256|SHA384|SHA512|MD5)$' -v ./internal/hashing

# 端到端 compute.File 基准（单算法 vs 默认三算法、热文件 vs 冷文件；
# 默认 64 MiB 与 256 MiB 两档，可用 BENCH_COMPUTE_MIB 覆盖为单档；
# 冷文件驱逐页缓存仅 linux/amd64 支持）
go test -tags benchsha256 -run '^$' -bench '^BenchmarkComputeHashes$' -benchtime=5x -v ./internal/compute

# CLI 端到端基准（10 KB / 1 MB / 256 MiB 热/冷；BENCH_CLI_BIN 可指定旧版二进制做前后对比；
# 冷文件驱逐页缓存仅 linux/amd64 支持）
go test -tags benchsha256 -run '^$' -bench '^BenchmarkCLI$' -benchtime=10x -v .

# 版本性能对比报告（手动 workflow_dispatch：Linux 对比 OpenSSL、Windows 对比 OpenHashTab；
# 结果写入 bench-results 分支 release-<version>/ 并上传 bench-report-<version> artifact）
# 同机纯内存哈希理论上界（bench-compare 的 Windows job 自动运行；也可本地单独验证）
go run ./tools/benchcompare/upperbound
# 更新 README 性能表：把 benchmark.json 保存为 docs/benchmarks/<version>.json 后执行
go run ./tools/benchtable render -in docs/benchmarks/v1.5.0.json -write
```

</details>

## 持续集成（CI）

`.github/workflows/ci.yml` 的行为：

- **触发**：推 `main` / PR（`*.go`、`*.s`、`go.mod`、`go.sum` 或工作流文件变化时触发），也支持手动 `workflow_dispatch`；同一分支 / 标签上的新推送会取消尚未完成的旧运行
- **实验分支不自动跑 CI**：`exp/sha2-avx2-opt` 等实验分支的 push 不触发完整 CI；性能基准 `bench-sha256.yml` 也改为仅保留 `workflow_dispatch` 手动触发（避免合并删除实验分支后留下失效触发器）。合并前通过 PR 到 `main` 触发完整测试（PR 触发不受分支限制），必要时手动 `workflow_dispatch`
- **只改文档不跑 CI**：仅当 `*.go`、`*.s`、`go.mod`、`go.sum` 或工作流文件变化时才触发；README、LICENSE 等改动不会触发（`v*` 标签推送不受此限制，始终走发布流程）
- **缓存**：通过 `actions/setup-go` 缓存 Go 模块与构建缓存（以 `go.mod` 为缓存键）

| Job | 运行环境 | 内容 |
| :--- | :--- | :--- |
| `test-windows` | `windows-latest`（x64） | `go vet` + 单元测试 + 冒烟测试（核对 `hello world\n` 的 MD5/SHA256/SHA512、`-FilePath` 写法、文件不存在时返回非 0）；同时构建图形版 `file-hasher-gui.exe`（`-H=windowsgui`） |
| `test-unix` | `ubuntu-latest`（amd64）、`ubuntu-24.04-arm`（arm64）、`macos-26-intel`（Intel） | 每个架构各测一个最新版：同样的 `go vet` + 单元测试 + 冒烟测试。`ubuntu-latest` 上额外做生成器一致性校验：`go run ./tools/genbench` 后 `git diff --exit-code internal/hashing/sha256_avx2_bench_amd64.s`，保证基准变体汇编与生成器同步。macOS Apple Silicon 的 `macos-latest` 因托管 runner 近期经常无法分配，暂时从矩阵移除，等 GitHub 官方扩容后再加回 |
| `test-race` | `ubuntu-latest` | `go test -race ./...` |
| `test-purego` | `ubuntu-latest` | `go vet/test -tags purego ./...` + 纯 Go 回退二进制冒烟（含 BLAKE3）；校验 purego 依赖不含 `cpuid` 与上游 `lukechampine.com/blake3`、内置 blake3 不含汇编文件 |
| `test-goamd64` | `ubuntu-latest` | `GOAMD64=v1/v2/v3` 三种微架构基线各跑一遍 `go vet` + `go test` |
| `test-qemu-cpus` | `ubuntu-latest` | 用 `qemu-x86_64` 分别模拟 `qemu64`（无 AVX2）、`Haswell`（AVX2+BMI2 无 SHA-NI）、`Icelake-Server`（带 SHA-NI）、`max`，跑 internal/hashing 的哈希测试与根包/计算管线（internal/compute）/剪贴板测试，再做二进制冒烟，覆盖检测分支（无 AVX2 回退标准库 / AVX2 汇编 / 有 SHA-NI 交给标准库） |
| `fuzz-smoke` | `ubuntu-latest` | `FuzzSHA256AVX2`、`FuzzSHA224AVX2`、`FuzzSHA512AVX2`、`FuzzParseClipboard`、`FuzzParseArgs` 各 fuzz 25 秒 |
| `build` | `ubuntu-latest` | 交叉编译 4 个非 Windows 产物（linux/darwin × amd64/arm64；加上 Windows 共 5 个发布产物） |

**推送 `v*` 标签（发布流程）**

- 测试 job 通过 `if: !startsWith(github.ref, 'refs/tags/v')` 在 tag 上跳过（测试已在 `main` 上跑过），只执行发布构建
- `build-windows` 构建 Windows 产物后，`prerelease-windows` 先发布 **pre-release**（仅含 Windows 版本），即使其余平台构建排队 / 失败也能先拿到可用版本
- `release` 通过 `needs` 等待 `prerelease-windows` 结束，两个 job 串行执行，不会并发创建/删除同一个 GitHub Release（避免 `tag_name already exists` 竞态）；`prerelease-windows` 检测到正式 Release 已存在时直接跳过，绝不用预发布覆盖正式版；`release` 的条件只要求 `build-windows` 与 `build` 成功（预发布失败不阻塞正式版）
- 全部 5 个平台产物构建全部通过后（测试含 race / purego / GOAMD64 / QEMU / fuzz 在推 `main` / PR 时运行），`release` 自动打包（Windows `.zip`，Linux / macOS `.tar.gz`，均附 README / README.en.md / LICENSE / NOTICE / APACHE-LICENSE-2.0.txt）、生成 `SHA256SUMS`，并用完整正式版**覆盖**之前的 pre-release

**版本性能对比（`bench-compare.yml`，手动触发）**

- `openssl` job：`ubuntu-latest` 上从 GitHub Release 源码构建指定版本 OpenSSL（`openssl_version` 输入，默认 `4.1.1`，与自研 AVX2 汇编的上游版本一致；不使用 runner 自带 `libssl-dev` 的发行版版本），同机 ABCCBA 配对对比（`OPENSSL_ia32cap=":~0x20000000"` 强制 OpenSSL 走 AVX2，与自研 AVX2 汇编同路径），由 `tools/benchtable parse-openssl` 解析为 JSON（并从 `ROUND` 行重建逐轮配对比值，固定种子 bootstrap 给出 95% CI，写入 `ratio_ci_low/high`）
- `openhashtab` job：`windows-latest` 上运行 `tools/benchcompare/oht-compare.ps1`，同机交替对比归档在 `compare-baselines` 分支的 `HashEngineBenchmark.exe`（测试数据自动生成/复用；默认 9 轮；各场景先预热 2 次（不计入）再确定采样窗口；单次窗口 <0.5 s 的 many/small 场景在每轮内自动重复同一命令，目标窗口约 1 s、上限 12 次，并合并总工作量/总时间；逐轮配对 bootstrap 给出比值 95% CI）；并用 `tools/benchcompare/upperbound` 测同机纯内存哈希理论上界（单核三算法、N 线程 SHA-256/三算法；32 MiB 缓冲、每轮 8 次、3 轮取最好值）
- `report` job：`tools/benchtable merge -upper` 合并报告并把理论上界映射到各行、`render` 生成中英文 README 片段，写入 `bench-results` 分支 `release-<version>/`（JSON、README 片段、upper.json 与原始日志）并上传 artifact
- README 性能表由 `docs/benchmarks/<version>.json` 生成（`README.md` / `README.en.md` 的 `<!-- bench:start -->` / `<!-- bench:end -->` 区块）：把报告 `benchmark.json` 保存为 `docs/benchmarks/<version>.json` 后运行 `go run ./tools/benchtable render -in docs/benchmarks/<version>.json -write`。表中展示同机比值与理论上界占比，并以独立列标注 95% CI（CI 跨过 100% 时在相对值前标 `≈`；吞吐后括号为上界占比）；表题标注测量所用 CPU，比值随 CPU 微架构 / 虚拟化拓扑而变，不能当跨硬件常数，绝对值仅供参考。需要交叉验证时可顺序多次触发 `bench-compare.yml`（每次分配新的 runner/CPU，`bench-results` 提交历史保留每次报告），对比同一场景在不同 CPU 上的比值范围，而不是把不同 CPU 的数字平均成一个

## 许可证与第三方代码

项目采用 [MIT 许可证](../LICENSE)。两个 AVX2 SHA-2 汇编文件翻译自 OpenSSL 4.1.1（Apache-2.0），归属与上游信息见 [NOTICE](../NOTICE) 和 [APACHE-LICENSE-2.0.txt](../APACHE-LICENSE-2.0.txt)；SHA-3 直接使用 Go 标准库 `crypto/sha3`；BLAKE3 正常构建使用 `lukechampine.com/blake3` v1.5.3（MIT，间接依赖 `github.com/klauspost/cpuid/v2` v2.0.9，MIT），`-tags purego` 使用其纯 Go 子集副本 `internal/blake3`（MIT，改动见 [internal/blake3/UPSTREAM.md](../internal/blake3/UPSTREAM.md)），版权与许可证全文已写入 [NOTICE](../NOTICE)；[README](../README.md#许可证) 的许可证段也有摘要。
