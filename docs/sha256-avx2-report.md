# SHA256 AVX2 极致优化与对抗性安全实验报告

> 分支：`exp/sha256-avx2`  
> 环境：Windows amd64 / Go 1.27.5 / Intel i5-9300H（4 核 8 线程，Coffee Lake：**无 SHA-NI、无 AVX-512**，有 AVX2 + BMI1 + BMI2）/ 32 GB RAM  
> 对照：OpenSSL 4.1.1（`D:\Software\OpenSSL-Win64\bin\libcrypto-4-x64.dll`）、minio/sha256-simd v1.0.1、Go 1.27.5 标准库

## 0. 分支概览（相对 main）

- 分支：`exp/sha256-avx2`，基于 `main` 的 `e82b1df`（chore: 升级到 Go 1.27 并重新实测性能）
- 提交：`2e2f3c5 feat: 自研 AVX2 SHA256 汇编、读缓冲池与对抗性安全加固`
- 差异：**12 个文件，+3384 / −62**；无二进制、无临时文件、无新增第三方依赖（`go.mod` / `go.sum` 未变）

| 文件 | 状态 | 行数 | 作用与改动要点 |
|---|---|---:|---|
| `sha256_avx2_gen.go` | 新增 | +408 | AVX2 SHA256 汇编代码生成器（`//go:build ignore`，`go run sha256_avx2_gen.go` 产出 `.s`） |
| `sha256_avx2_amd64.s` | 新增 | +1580 | 生成的 SHA256 压缩函数：BMI 优化轮函数 + 双块 YMM 消息调度 + 16 轮循环 |
| `sha256_avx2_amd64.go` | 新增 | +138 | CPUID/XGETBV 特性检测（有 SHA-NI 时让位标准库）+ `sha256AVX2Digest` 摘要状态机 |
| `cpu_amd64.s` | 新增 | +22 | `cpuid` / `xgetbv` 汇编辅助 |
| `sha256_native_other.go` | 新增 | +12 | 非 amd64 / `purego` 的回退桩（返回 nil，走标准库） |
| `sha256_avx2_amd64_test.go` | 新增 | +280 | AVX2 SHA256 正确性：已知向量、多长度对拍、写入切分、非对齐、多块、512 MiB 边界、`FuzzSHA256AVX2` |
| `safety_test.go` | 新增 | +479 | 对抗性安全测试：故障注入、反压死锁、goroutine/句柄/堆泄漏、并发、畸形参数、病态剪贴板、新旧解析对拍、`FuzzParseClipboard`/`FuzzParseArgs` |
| `docs/sha256-avx2-report.md` | 新增 | +161 | 本报告 |
| `main.go` | 修改 | +251 / −43 | 读缓冲池（引用计数复用）、`newNativeState`、剪贴板解析改 O(n) 手写扫描、`chunkSize` 防御校验、错误路径 goroutine 修复 |
| `platform_unix.go` | 修改 | +8 / −3 | Unix 引擎工厂改用标准库 + 自研 AVX2 SHA256；`HASH_DEBUG` 输出同步 |
| `platform_windows.go` | 修改 | +27 / −2 | Windows 自动模式改混合引擎（SHA256 自研 AVX2 + 其余 OpenSSL）；`HASH_ENGINE=go/openssl` 语义保留 |
| `README.md` | 修改 | +18 / −14 | 特性、性能表、工作原理、环境变量、开发与测试说明同步 |

**审查建议顺序**：先看 `main.go` 的 `computeHashes` 与 `parseClipboardHashes` diff（行为变化集中在这里）→ `platform_*.go`（引擎选择）→ `sha256_avx2_amd64.go`（检测与摘要）→ `sha256_avx2_gen.go`（汇编生成逻辑，配 `sha256_avx2_amd64.s` 对照）→ 两个测试文件 → 本报告。

**行为兼容性**：CLI 参数与输出格式不变（仅 `HASH_DEBUG` 多一行引擎说明）；`HASH_ENGINE=go` 现在包含自研 AVX2（文档已说明）；非 amd64 平台编译产物不含新增汇编；不新增依赖。

## 1. 结论

| 项目 | 结果 |
|---|---|
| 自研 AVX2 SHA256 单核吞吐（8 MiB 内存块，交错测量中位数） | **~413–418 MB/s** |
| Go 1.27.5 标准库（AVX2 汇编） | ~367–371 MB/s（自研快 **12–13%**） |
| OpenSSL 4.1.1（AVX2） | ~419–425 MB/s（自研与之**持平**，差 1–2%） |
| minio/sha256-simd v1.0.1 `New()` | 本机无 SHA-NI，直接回退 `crypto/sha256`，与标准库完全相同 |
| minio/sha256-simd `Sum256()`（无 SHA-NI 时的坑） | 走自身纯 Go 通用实现，仅 ~174 MB/s（比标准库 `Sum256` 慢 2.2 倍） |
| 读缓冲池 | 256 MiB 文件分配从 **272 MB → 16 MB**（127 → ~32 次分配），`computeHashes` 端到端 ≈ 纯哈希核心速度 |
| 端到端 256 MiB（SHA256，CLI 实测中位数） | 自研 AVX2 691 ms vs 纯 OpenSSL 708 ms（持平略快） |
| 对抗性安全实验 | 发现并修复 2 个真实问题（病态剪贴板输入秒级卡顿、`chunkSize<=0` 死循环风险）；泄漏/竞态/边界/Fuzz 全部通过 |

结论：**file-hasher 的 SHA256 不再有性能差距**——无 OpenSSL 的平台（Linux/macOS 或未装 OpenSSL 的 Windows）从标准库 367–371 MB/s 提升到 413–418 MB/s；Windows 有 OpenSSL 时混合引擎用自研 AVX2 跑 SHA256、OpenSSL 跑其余算法，实测持平或略优。带 SHA-NI 的 CPU 仍走标准库/OpenSSL 的硬件指令（1.5–2 GB/s），不退化。

## 2. 优化内容

### 2.1 自研 AVX2 SHA256 压缩函数（手写汇编 + 生成器）

- `sha256_avx2_gen.go`（`//go:build ignore`）：代码生成器，`go run sha256_avx2_gen.go` 产出 `sha256_avx2_amd64.s`
- 轮函数（24 条指令/轮，按 Intel《Fast SHA-256 Implementations on Intel Architecture Processors》的 BMI 优化写法）：
  - BMI2 `RORX` 做循环移位（三操作数、不破坏源寄存器）
  - BMI1 `ANDN` 直接算 `~e & g`，`LEA` 做三操作数加法（`a += Σ0(a)`、`h += f&e` 等）
  - Σ0(a) 跨轮流水累加（本轮算好、下一轮开头用 `LEA` 加进新 a），缩短关键路径
- 消息调度（29 条/4 字，向量化）：
  - **一次处理两个连续块**：YMM 低 128 位 = 块 A，高 128 位 = 块 B；调度对两块并行，第二块轮函数直接复用已算好的 W+K
  - σ1 用 64 位右移技巧：把 32 位字复制进 64 位通道（`x<<32|x`），`v>>17` / `v>>19` 的低 32 位正好是 `ROTR17` / `ROTR19`，再异或 `SHR10` 并用 `VPSHUFB` 摆位，比常规 32 位移位省 8 条/组
  - 调度指令与块 A 轮函数交错发射（4 轮一组），隐藏向量指令延迟
- 代码结构：块 A 前 48 轮 + 调度按 **16 轮为一轮循环**（窗口寄存器转 4 次回到原位），块 A 后 16 轮与块 B 64 轮同样 16 轮循环；热代码约 6 KB，可放进 CPU 的 uop cache（全展开版实测慢 3%）
- 运行时检测（`cpu_amd64.s` + `sha256_avx2_amd64.go`，零新增依赖）：
  - 自写 CPUID/XGETBV 汇编，检查 AVX2 + BMI1 + BMI2 + OSXSAVE + XCR0(XMM/YMM)
  - **有 SHA-NI 时让位**给 Go 标准库（SHA-NI 汇编更快）
  - 非 amd64 / `purego` 自动回退标准库（`sha256_native_other.go`）
- 自实现 `sha256AVX2Digest`（标准 FIPS 180-4 填充，`Sum` 不破坏状态，语义与标准库 `hash.Hash` 一致）

### 2.2 读缓冲池（`main.go`）

- 原来每读一块 `make([]byte, chunkSize)` 新分配（256 MiB 文件共分配 ~272 MB）；改为固定 4 块循环复用（通道容量 2 + 处理中 1 + 读取中 1），`chunkBuf` 引用计数，最后一个工作线程用完归还
- 出错的工作线程同样归还缓冲，不会让读线程卡在缓冲池上

### 2.3 引擎调度

- `platform_unix.go`：Go 标准库 + 自研 AVX2 SHA256
- `platform_windows.go`：自动模式为**混合引擎**——SHA256 用自研 AVX2（无 SHA-NI 时），MD5/SHA1/SHA384/SHA512 用 OpenSSL（OpenSSL 的 SHA384/512 仍快 ~17–20%）；`HASH_ENGINE=go` 走标准库+AVX2，`HASH_ENGINE=openssl` 保持纯 OpenSSL

### 2.4 对抗性实验发现并修复的问题

1. **病态剪贴板文本导致秒级卡顿（DoS 风险）**
   - 剪贴板文本长度不可控，原实现用 Go `regexp` 全量扫描；1 MB 病态输入实测 0.96 s，`sha256 (` 重复 13 万次 2.03 s，2 MB `f…f a…a` 2.09 s（`(?i)` 字符类 + `{0,512}` 有界重复在 Go 正则里代价很高）
   - 修复：`parseClipboardHashes` 全部改为 **O(n) 手写逐字节扫描**，不再使用正则；语义与原三条正则完全等价（ASCII 大小写不敏感、2..16 字符算法名 token、32..128 位十六进制、非重叠匹配与 32 条上限、BSD 括号内 0..512 字符限制）
   - 效果：同样输入 **0.5–5 ms**（约 200–2500× 提速）；通过 2 万条随机生成对拍 + 32 万次差分 Fuzz 确认行为一致
2. **`chunkSize <= 0` 会让 `computeHashes` 死循环**（`io.ReadFull` 空缓冲返回 `(0, nil)`）；CLI 参数校验会拦住，但直接调用不安全。已加防御性校验返回错误
3. **错误路径 goroutine 泄漏隐患**（优化过程中一并修复）：某个算法状态创建失败时，原代码已启动的工作线程会永久阻塞在通道上；改为先创建全部状态再启动线程

## 3. 性能实测数据

### 3.1 单核 SHA256 纯哈希吞吐（8–16 MiB 内存块）

同进程内三种实现**交替测量**（抵消笔记本 CPU 频率波动），各 9 轮取中位数：

| 实现 | 中位数 | 说明 |
|---|---:|---|
| 自研 AVX2 汇编 | **401–418 MB/s**（多轮测量） | 峰值 433–443 MB/s |
| Go 1.27.5 标准库 | 361–371 MB/s | Go 1.27 自带 AVX2 汇编 |
| OpenSSL 4.1.1 | 419–425 MB/s | 与自研持平 |

> 说明：机器是笔记本，CPU 频率/温度波动会让单次 `go test -bench` 数字漂移 ±10%，所以以交替测量为准。早期全展开版自研 ~411 MB/s，改成 16 轮循环（uop cache 友好）后 ~425 MB/s；调度从 37 条/组精简到 31 条/组后再 +1–2%。

### 3.2 端到端（256 MiB 文件，CLI 实际进程，交错 5 轮中位数）

| 场景 | 耗时 | 吞吐 |
|---|---:|---:|
| SHA256 自研/混合 | 691 ms | 370 MB/s |
| SHA256 纯 OpenSSL | 708 ms | 362 MB/s |
| 默认三算法 混合（自研 SHA256 + OpenSSL 其余） | 800 ms | 320 MB/s |
| 默认三算法 纯 OpenSSL | 808 ms | 317 MB/s |
| 默认三算法 纯 Go + 自研 AVX2 | 788 ms | 325 MB/s |

（另一轮较早测量为 685–746 ms 区间；三算法模式受多核睿频/温度影响更大，三条路径差距在 ±3% 内。）

### 3.3 缓冲池

| 指标（256 MiB 文件，`computeHashes`） | 改造前 | 改造后 |
|---|---:|---:|
| 内存分配 B/op | ~272,650,000 | ~16,780,000（4 × 4 MB 缓冲） |
| 分配次数 allocs/op | ~127 | ~32 |
| 端到端吞吐（stdlib 引擎） | ~398 MB/s | ≈ 纯哈希核心速度（I/O 被读/算重叠隐藏） |

块大小对比（4 MB 默认 vs 1 MB / 8 MB / 256 KB）：4 MB、1 MB、8 MB 基本一致，256 KB 略慢（多 ~4%）；默认保持 4 MB。

## 4. 对抗性安全实验

新增 `safety_test.go`（跨平台，随 `go test ./...` 跑）与 `sha256_avx2_amd64_test.go` 扩展：

| 实验 | 方法 | 结果 |
|---|---|---|
| 故障注入 | 工作线程 `Write` 在第 1/3 次开始报错（3 线程混合），看门狗 15 s | 不卡死；正常线程结果正确；故障后再跑正常任务结果正确（缓冲池未被污染） |
| 反压死锁 | `GOMAXPROCS=1`，`chunkSize=61`（不能整除，覆盖 `ReadFull` 部分读），一个慢 worker（20 µs/块，共 1075 块） | 0.69 s 完成，无死锁，结果与标准库一致 |
| goroutine / 句柄 / 堆泄漏 | 100 轮：正常三算法 + 状态创建失败 + 文件不存在 + 目录路径 | goroutine 2→2；HeapAlloc 622032→378800；HeapObjects 628→628；`os.Remove` 成功（无句柄泄漏） |
| 并发压力 + 竞态 | 8 goroutine × 15 轮，5 种 chunkSize（64 B..1 MB）混合 `newStdState`/`newNativeState`；`go test -race -short ./...` | 结果全部一致；**无 data race** |
| 非对齐 / 多块 | 切片偏移 0..63 × 1..1001 块；直接调压缩函数偏移 0..7 × 1..33 块（含奇数块单块路径） | 全部与标准库一致 |
| 压缩函数长度边界（新增） | 直接调用：nil、0..63 字节、非 64 倍数 64..257；块数 1..129 | 发现并修复：修复前 len=0 访问地址 0 崩溃、len=1/63 越界读并污染 state；修复后短输入无操作、非倍数只处理完整块，全部正确 |
| 保护页边界（新增） | Windows `VirtualAlloc` / Linux·macOS `mmap` 前后 `PROT_NONE` 保护页：摘要长度 0..4096 末尾贴页、页首起始、多种切分；直接压缩 1..64 块末尾/起始贴页；state 贴页边界；短/非倍数贴页 | 修复后全部通过，无输入/state 越界读写 |
| 摘要切分穷举（新增） | 0..200 字节所有二段切分（约 2 万种）+ 逐字节写入 + 零长度写入穿插 + 中途/重复 Sum | 全部与标准库一致 |
| Reset / Sum 契约（新增） | 陈旧缓冲 Reset、调用方缓冲写入后篡改、Sum 追加前缀、修改 Sum 返回值、Sum 后继续写、空摘要、Write 返回值 | 全部通过 |
| 并发回溯 / GC 压力（新增） | 4 goroutine 反复哈希 256 KiB + 中途 Sum；主线程循环 `runtime.Stack(all)` + `runtime.GC` 300 ms | 全部正确，无崩溃/回溯异常 |
| 大长度边界 | 512 MiB（= 2^32 bit）与 512 MiB+1 字节（另测过 -1 字节） | 与标准库一致，验证 64 位长度字段与填充编码 |
| 非法缓冲大小 | `chunkSize` 0 / -1 / -4096 | 立即返回错误，不再挂起 |
| 畸形 CLI 参数 | 16 类：超长数字、负数、边界 4095/4096/64MB+1、重复文件、4096 个 `-`、NUL、超长 `-a` 等 | `parseArgs` 不 panic |
| 病态剪贴板文本 | 7 种 1–2 MB 输入（全 `a`、全 `0`、`sha256:` 重复、`sha256 (` 重复、全空格、`f…f a…a` 等） | 修复前 0.96–2.09 s → 修复后 **0.5–5 ms** |
| 新旧解析对拍 | 旧正则实现留作基准：随机生成 2 万条结构化输入 + 保留 4000 条回归 + 差分 Fuzz | 0 差异 |
| Fuzz（覆盖率引导） | `FuzzSHA256AVX2` 1,297,943 次（强化后 20 s 又跑 153,956 次）；`FuzzParseClipboard` 2,009,206 次；`FuzzParseArgs` 1,492,873 次；差分 Fuzz 322,508 次 | 全部通过，0 mismatch / 0 panic |

### 4.1 实验与测试函数对照

| 实验 / 验证项 | 测试函数（文件） | 备注 |
|---|---|---|
| 故障注入：Write 报错 | `TestComputeHashesFailingWorker`（`safety_test.go`） | 15 s 看门狗防死锁 |
| 反压 / 小块 / 慢 worker | `TestComputeHashesSmallChunksSlowWorker`（`safety_test.go`） | `GOMAXPROCS=1`，`chunkSize=61` |
| goroutine / 句柄 / 堆泄漏 | `TestComputeHashesNoLeaks`（`safety_test.go`） | 100 轮 + 3 类错误路径 |
| 并发压力 / 竞态 | `TestComputeHashesConcurrent`（`safety_test.go`） | 配合 `go test -race -short ./...` |
| 非法缓冲大小 | `TestComputeHashesInvalidChunkSize`（`safety_test.go`） | 0 / -1 / -4096 |
| 畸形 CLI 参数 | `TestParseArgsWeird`（`safety_test.go`） | 16 类畸形输入 |
| 病态剪贴板文本 | `TestClipboardPathological`（`safety_test.go`） | 7 种 1–2 MB 输入，阈值 300 ms |
| 新旧解析对拍 | `TestParseClipboardMatchesReference`、`FuzzParseClipboard`（`safety_test.go`） | 旧正则实现作基准 |
| AVX2 SHA256 正确性 | `TestSHA256AVX2KnownVectors`、`TestSHA256AVX2MatchesStdlib`、`TestSHA256AVX2BlockDirect`、`TestNewNativeStateMatchesStdlib`（`sha256_avx2_amd64_test.go`） | 对拍标准库 |
| 非对齐 / 多块 | `TestSHA256AVX2UnalignedAndManyBlocks`（`sha256_avx2_amd64_test.go`） | 偏移 0..63 × 1..1001 块 |
| 压缩函数长度边界 | `TestSHA256AVX2BlockBoundary`（`sha256_avx2_amd64_test.go`） | nil/短输入无操作、非 64 倍数向下取整、块数 1..129 |
| 摘要切分穷举 | `TestSHA256AVX2DigestExhaustiveSplits`（`sha256_avx2_amd64_test.go`） | 0..200 字节全部二段切分 + 逐字节 + 零长度 + 中途 Sum |
| Reset / Sum 语义 | `TestSHA256AVX2DigestResetAndSumSemantics`（`sha256_avx2_amd64_test.go`） | 陈旧缓冲、调用方篡改、Sum 追加/返回值、空摘要 |
| 并发回溯 / GC 压力 | `TestSHA256AVX2ConcurrentStress`（`sha256_avx2_amd64_test.go`） | 4 goroutine + `runtime.Stack(all)` + `runtime.GC` |
| 保护页边界 | `TestSHA256AVX2GuardPageDigest`、`TestSHA256AVX2GuardPageDirect`（`sha256_guardpage_amd64_test.go`） | 平台辅助：`guardpage_windows_test.go` / `guardpage_unix_test.go` |
| 512 MiB 长度边界 | `TestSHA256AVX2LargeLengthBoundary`（`sha256_avx2_amd64_test.go`） | `-short` 跳过，默认跑 |
| Fuzz：SHA256 | `FuzzSHA256AVX2`（`sha256_avx2_amd64_test.go`） | 随机切分写入对拍 |
| Fuzz：CLI 参数 | `FuzzParseArgs`（`safety_test.go`） | 不 panic |

## 5. 正确性与兼容性验证

- `go test ./...`（含新增对拍/对抗/Fuzz 种子测试）：通过，~11.3 s
- `go test -race -short ./...`：通过，~10.3 s
- `go vet ./...`：通过（含 asmdecl 对汇编函数签名的检查）
- 交叉编译五平台：linux/amd64、linux/arm64、darwin/amd64、darwin/arm64、windows/amd64 全部通过；跨平台测试编译 linux/amd64、darwin/amd64、darwin/arm64、windows/amd64 通过
- 三种引擎（混合 / 纯 OpenSSL / 纯 Go+AVX2）对同一 256 MiB 文件五种算法输出完全一致
- 边界语义：`sha256BlockAVX2` 只处理 `len(data)` 向下取整后的完整 64 字节块，不足 64 字节直接返回（不读输入、不改 state）；摘要状态机自身只会传入 64/128/64 的倍数

## 6. 局限与未验证项

- **SHA-NI 机器未实测**（本机没有）：静态推断标准库/OpenSSL 的 SHA-NI 更快，代码已自动让位；AVX2 路径在带 SHA-NI 的 CI 机器上仍会被单元测试直接覆盖（`cpuHasAVX2BMI2()` 判断）
- Linux/macOS 仅交叉编译，未实机跑测试；`-race` 不感知汇编对 `state` 内存的读写，汇编正确性靠逐字节对拍 + 130 万次 Fuzz 覆盖
- 未做 4 GiB 以上文件实机测试（2^32 bit 长度边界已覆盖 64 位长度编码逻辑）；未做 Windows ACL/恶意文件系统实验（工具只读打开文件，失败路径已覆盖）

## 7. 复现方式

```bash
go vet ./...
go test ./... -v              # 含对抗性测试、对拍、512MiB 边界（-short 可跳过）
go test -race -short ./...    # 竞态检测

go run sha256_avx2_gen.go     # 修改生成器后重新生成 sha256_avx2_amd64.s

# 覆盖率引导 Fuzz（各跑十几秒即可）
go test -run '^$' -fuzz FuzzSHA256AVX2 -fuzztime=20s .
go test -run '^$' -fuzz FuzzParseClipboard -fuzztime=20s .
go test -run '^$' -fuzz FuzzParseArgs -fuzztime=20s .
```

## 8. 变更文件

核心实现：
- `sha256_openssl_avx2_amd64.s` — 生产用 SHA256 AVX2 压缩函数，逐指令翻译自 OpenSSL `sha256_block_data_order_avx2`（Apache-2.0，归属见 `NOTICE` / `APACHE-LICENSE-2.0.txt`）
- `cpu_amd64.s` — CPUID / XGETBV 汇编辅助
- `sha256_avx2_amd64.go` — CPU 特性检测 + `sha256AVX2Digest` 状态机（调用 `sha256BlockAVX2`）
- `sha256_native_other.go` — 非 amd64 / purego 回退桩
- `sha256_avx2_amd64_test.go` — AVX2 SHA256 正确性测试（对拍/非对齐/多块/大长度/Fuzz）
- `safety_test.go` — 对抗性安全测试（故障注入/反压/泄漏/并发/病态输入/对拍/Fuzz）

基准与实验基础设施（`benchsha256` 构建标签，常规 `go test ./...` 不编译）：
- `sha256_avx2_gen.go` — 自研实现与微架构变体的代码生成器（生成 `sha256_avx2_bench_amd64.s`）
- `sha256_avx2_bench_amd64.s` — 基准变体汇编（自研原始实现 `sha256BlockBenchOurs` + align/ptr/schedfirst 等变体）
- `bench_sha256_amd64_test.go` — 同进程 ABCCBA 配对基准（ours / ossl-asm / stdlib / OpenSSL 子进程）
- `bench/openssl_bench.c` — OpenSSL EVP SHA256 吞吐基准 C 程序（子进程方式参与同轮配对）
- `.github/workflows/bench-sha256.yml` — GitHub Actions 基准工作流（3 Linux + 1 Windows runner，结果回传到 `bench-results-*` 分支，带 Go 构建缓存与 openssl_bench 二进制缓存）

修改：
- `main.go` — 读缓冲池、`newNativeState`、剪贴板 O(n) 手写扫描、`chunkSize` 校验、错误路径修复
- `platform_unix.go` — Unix 引擎工厂改用标准库 + AVX2 SHA256
- `platform_windows.go` — Windows 混合引擎（SHA256 AVX2 + 其余 OpenSSL）
- `README.md` — 更新特性、性能、工作原理、环境变量、开发与测试说明、第三方归属
- `NOTICE` / `APACHE-LICENSE-2.0.txt` — OpenSSL 衍生代码归属与许可证全文

## 9. CI 配对基准与 OpenSSL AVX2 移植（最终实现）

### 9.1 为什么用 CI 做基准

笔记本上同进程测量噪声 ±5%，无法判断 1–3% 的微架构差异。新增 `.github/workflows/bench-sha256.yml`：

- 每次推送在 3 个 `ubuntu-latest` + 1 个 `windows-latest` 上并行跑；Linux 用 `taskset` 绑核
- 同进程 ABCCBA 对称采样（正序 + 逆序，各测 15 轮，32 MiB 缓冲，关闭 GC），输出各实现中位数与**逐轮配对比值**（p25/p75）
- OpenSSL 对比：由于 Go 不允许 cgo 与汇编同包，用独立 C 程序 `bench/openssl_bench.c`（EVP_Digest，预热 1 次 + 计时 3 次取中位数），由 Go 测试以子进程方式加入同一轮配对；子进程继承 `OPENSSL_ia32cap=":~0x20000000"`（清 CPUID.7:EBX 的 SHA 位），强制 OpenSSL 走 AVX2 路径，与自研 AVX2 比同一条指令路径
- 结果 force-push 到 `bench-results-linux-1/2/3`、`bench-results-windows-1` 分支的 `result.txt`，本地 `git fetch` 即可读取
- 缓存：`actions/setup-go` 缓存模块/构建缓存，另显式缓存 `~/.cache/go-build` 与 `openssl_bench` 二进制（按源码哈希）
- 噪声降到 **±0.2–0.5%**（p25/p75），比笔记本好一个数量级；但 runner 硬件每次随机（采样到 AMD EPYC 7763 / 9V74、Intel Xeon 8370C / 8573C / 6973P-C / 6975P-C），**只能比较同一次 job 内的比值**；同一 CPU 上二进制布局变化也能让同一实现波动 ±2.5%

### 9.2 微架构变体实验（逐项尝试，均未达 5% 门槛，未采纳）

| 变体 | 说明 | EPYC 7763 | EPYC 9V74 | Xeon 8573C | 结论 |
|---|---|---:|---:|---:|---|
| align16 / align32 | 热循环前 `PCALIGN` | −6.0% / −3.4% | +2.4% | ≈0 | 方向随 CPU 反转，不能通用 |
| ptr / ptr-align | R14 改基址指针去变址寻址 | ≈0 | ≈0 | ≈0 | 无收益 |
| ptr8 / ptr8-a16 / ptr8-na | 块 B 改 8 轮循环的组合 | −0.5% | −1.3~1.7% | ≈0 | 变慢 |
| schedfirst / sf-ptr | 按 OpenSSL 式 S+3R 交错（仍用我们的调度指令顺序） | −2.5~2.9% | −0.4~0.6% | 未采样到 | 变慢 |

另外实测自研原版相对 OpenSSL AVX2：EPYC 7763 +0.1~+2.6%（布局相关）、EPYC 9V74 +0.2%、Xeon 8573C −2.9%、Xeon 6973P-C −1.9%、Xeon 6975P-C −2.7%。差距都在 3% 以内且随 CPU/布局变化，按 5% 门槛不再调微排布。

### 9.3 移植 OpenSSL AVX2 实现（吃掉与 OpenSSL 的差距）

- OpenSSL 的 `sha256_block_data_order_avx2` 由 `crypto/sha/asm/sha512-x86_64.pl` 生成：块 A 用 16 轮循环（×3）+ 最后 16 轮展开，块 B 用 8 轮循环（×8），块 A 循环体 517 条指令（自研 512 条，逐类指令数完全相同）
- 翻译方式：脚本逐行把 GAS/AT&T 转为 Go Plan 9 汇编，保持轮函数、消息调度、交错顺序与寄存器分配不变；适配 Go 调用约定：
  - 固定 Go 栈帧 `$640`（原 RSP0 对应 SP+512），去掉 CFI 指令、callee-saved 保存/恢复与动态栈对齐
  - OpenSSL 的块 A 循环通过每次迭代把 `%rsp` 下移 128 字节来轮转 512 字节 W+K 栈窗口；Go 汇编不应改动 SP，因此利用循环期间完全空闲的 `%rsi` 承担窗口指针（`(%rsp)`→`(%rsi)`、`lea -64(%rsp),%rsp`→`lea -64(%rsi),%rsi`），每对块开始时保存 `inp+64`、块 A 结束后恢复
  - `vmovdqa`→`vmovdqu`；`cmoveq %rsp,%r12` 改为先用 `leaq` 把虚拟 RSP0 地址放进 R13 再 `cmov`（不破坏标志位，保证随后的 `jbe` 正确）
- 归属：`NOTICE` + `APACHE-LICENSE-2.0.txt`，文件头注明 OpenSSL 版权、作者、许可证与修改说明
- 正确性：现有全部 AVX2 测试（已知向量、多长度/写入切分、非对齐偏移 0..63 × 1..1001 块、512 MiB 长度边界、直接调压缩函数）、3000 次随机长度/切分压力测试（≤1 MiB）全部通过；Fuzz 目标通过

### 9.4 CI 配对实测（生产符号 `sha256BlockAVX2` = 翻译版）

| Runner CPU | 自研原版 base | 翻译版 ossl-asm | OpenSSL 子进程 | base / ossl-asm | ossl-asm / openssl |
|---|---:|---:|---:|---:|---:|
| Xeon Platinum 8370C | 401.4 MB/s | 403.6 MB/s | 402.9 MB/s | −0.46% | +0.16% |
| Xeon Platinum 6973P-C | 510.9 MB/s | 519.2 MB/s | 522.1 MB/s | −1.72% | −0.12% |
| Xeon Platinum 6975P-C | 490.9 MB/s | 501.6 MB/s | 504.1 MB/s | −2.18% | −0.49% |
| i5-9300H 笔记本（本地） | 409.5 MB/s | 432.0 MB/s | — | −5.0% | — |

翻译版与 OpenSSL 自带实现持平（±0.5% 内），在 Intel Xeon 上比自研原版快 0.5–2.2%（笔记本上约 5%）。最终生产实现改为翻译版；自研原始实现与各变体保留为基准变体（`sha256_avx2_bench_amd64.s`，仅 `benchsha256` 标签编译），旧的 `sha256_avx2_amd64.s` 已删除。

复现：推送 `exp/sha256-avx2` 或在 GitHub Actions 手动触发 `SHA256 AVX2 Bench`，然后：

```bash
git fetch origin +refs/heads/bench-results-linux-1:refs/remotes/origin/bench-results-linux-1
git show refs/remotes/origin/bench-results-linux-1:result.txt
```
