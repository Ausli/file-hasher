# SHA256 AVX2 优化与实验工作日志（交接文档）

> 分支：`exp/sha256-avx2`（最新提交 `f72d496`，另见 `6ee1570` 等）
> 对应报告：`docs/sha256-avx2-report.md`（结论/数据/变更总览）；本文档偏重**过程、方法、踩过的坑与当前状态**
> 环境：Windows amd64 / Go 1.27.5 / 本机 Intel i5-9300H（4 核 8 线程，无 SHA-NI，有 AVX2+BMI1+BMI2）/ 32 GB RAM；本地 OpenSSL 4.1.1（`D:\Software\OpenSSL-Win64\bin\libcrypto-4-x64.dll`）

---

## 0. 当前状态一览

### 分支与提交（`exp/sha256-avx2`，基于 `main` 的 `e82b1df`）

| 提交 | 内容 |
|---|---|
| `2e2f3c5` | feat: 自研 AVX2 SHA256 汇编、读缓冲池与对抗性安全加固（原始大提交） |
| `4d469a3` | docs: 报告补充相对 main 的变更概览、逐文件说明与实验-测试索引 |
| `7112f74` → `18681c4` → `3fc1df5` | ci/bench: GitHub Actions 配对基准（几轮迭代：先 cgo 失败 → 子进程方案） |
| `e4b7eb0` | bench: 生成器支持多变体（align/ptr/ptr-align/ptr8） |
| `c7f961b` | bench: 第二轮变体（PCALIGN 16、schedfirst、ptr8 组合），CI 加 linux-3 |
| `6ee1570` | feat: 翻译 OpenSSL AVX2 SHA256 汇编（Apache-2.0 归属）并接入基准 |
| `f72d496` | refactor: 生产 AVX2 实现切换为翻译版；自研实现与变体保留为 bench 变体；README/报告更新 |

> 分支上还有一笔只加本文档的提交（见 `git log`）。

### 文件现状

生产代码（无构建标签）：
- `sha256_openssl_avx2_amd64.s` — **生产用 SHA256 AVX2 压缩函数**，逐指令翻译自 OpenSSL `sha256_block_data_order_avx2`（Apache-2.0，含归属头）；入口已加边界保护（`len(data)` 向下取整到 64 的倍数，不足 64 字节直接返回）
- `sha256_avx2_amd64.go` — CPUID/XGETBV 特性检测、`sha256AVX2Digest`（调用 `sha256BlockAVX2`，即上面的翻译版）、`detectSHA256AVX2`（有 SHA-NI 时让位标准库/OpenSSL）
- `cpu_amd64.s`、`sha256_native_other.go` — CPUID 辅助与跨平台回退桩
- `main.go`、`platform_unix.go`、`platform_windows.go` — 缓冲池、混合引擎、剪贴板手写解析、`chunkSize` 校验等
- `sha256_avx2_amd64_test.go`、`sha256_guardpage_amd64_test.go`、`guardpage_windows_test.go`、`guardpage_unix_test.go`、`safety_test.go`、`main_test.go` — 正确性/边界/保护页/对抗性安全/原有测试
- `NOTICE`、`APACHE-LICENSE-2.0.txt` — OpenSSL 衍生代码归属与许可证全文
- `README.md`、`docs/sha256-avx2-report.md`、`docs/sha256-avx2-worklog.md`

基准/实验基础设施（只在 `benchsha256` 构建标签下编译，常规 `go test ./...` 不编译）：
- `sha256_avx2_gen.go`（`//go:build ignore`）→ 生成 `sha256_avx2_bench_amd64.s`
  - 内含自研原始实现 `sha256BlockBenchOurs` + 微架构变体（Ptr8 / Align16 / SchedFirst / SchedFirstPtr / Ptr8a16 / Ptr8na）及自己的掩码/K 表
- `bench_sha256_amd64_test.go` — 同进程 ABCCBA 配对基准（当前列表：`ours` / `ossl-asm`（生产 `sha256BlockAVX2`）/ `stdlib` / `openssl` 子进程）
- `bench/openssl_bench.c` — OpenSSL EVP SHA256 吞吐基准 C 程序（子进程方式参与同轮配对）
- `.github/workflows/bench-sha256.yml` — GitHub Actions 基准工作流

已删除：旧的 `sha256_avx2_amd64.s`（自研实现已迁到 bench 变体文件里）。
分支清理：`bench-results-*` 远端分支已删除（若以后再次推送触发 bench workflow 会重新创建）。

---

## 1. 本阶段做了什么（时间线）

1. **与 minio/sha256-simd 对比**（早期）：本机无 SHA-NI 时 minio v1.0.1 的 `New()` 直接回退 Go 标准库；`minio.Sum256()` 走纯 Go 通用实现只有 ~174 MB/s（坑）。OpenSSL 端到端比 minio 快 12–19%。
2. **自研 AVX2 SHA256 汇编**：写生成器 `sha256_avx2_gen.go` 产出 Plan 9 汇编，无 SHA-NI 的 amd64 上比 Go 标准库快 12–14%，最初与 OpenSSL 打平/略快。
3. **读缓冲池 + 引擎调度**：`computeHashes` 读缓冲从每块 `make` 改为固定 4 块复用（引用计数），256 MiB 文件分配 272 MB → 16 MB；Windows 混合引擎（SHA256 用 AVX2，其余 OpenSSL）；修复“某个算法状态创建失败时已启动的 worker 永久阻塞在通道上”的 goroutine 泄漏隐患。
4. **对抗性安全实验**（`safety_test.go`）：故障注入、慢 worker 反压、goroutine/句柄/堆泄漏、并发 + `-race`、非对齐/多块、512 MiB 长度边界、非法 `chunkSize`、畸形 CLI 参数、病态剪贴板文本、新旧解析对拍、4 个 Fuzz 目标。**发现并修复两个真实问题**：
   - 病态剪贴板文本让 Go `regexp` 耗时 0.96–2.09 s（DoS）→ 改 O(n) 手写扫描后 0.5–5 ms；与旧正则实现对拍 + 32 万次差分 Fuzz 等价
   - `chunkSize <= 0` 会让 `io.ReadFull` 空转死循环 → 加校验返回错误
5. **分支/报告/提交**：整理为 `exp/sha256-avx2` 分支，写 `docs/sha256-avx2-report.md`。
6. **追 OpenSSL 差距**：
   - 本机笔记本噪声 ±5%，测不准 1–5% 差异
   - 搭建 **GitHub Actions 配对基准实验室**（同进程 ABCCBA + OpenSSL 子进程 + 配对逐轮比值），噪声降到 ±0.2–0.5%
   - 做两轮微架构变体实验（对齐、基址指针、块 B 8 轮循环、OpenSSL 式调度交错）→ 全部未达 5% 门槛/方向随 CPU 反转，不采纳
   - 按用户要求“协议没问题，加附加协议即可”，**把 OpenSSL 的 AVX2 汇编逐指令翻译进 Go**，CI 实测与 OpenSSL 自带实现持平（±0.5%），比自研原版在 Intel Xeon 上快 0.5–3.1%（笔记本上约 5%）
   - 切换生产符号 `sha256BlockAVX2` 为翻译版，旧自研实现降级为 bench 变体；更新 README/报告；新增 `NOTICE` + `APACHE-LICENSE-2.0.txt`

---

## 2. 关键改进与实现方法

### 2.1 自研 AVX2 实现（现保留为 bench 变体 `sha256BlockBenchOurs`）

- 轮函数 24 条指令/轮：`RORX` 做循环移位、`ANDN` 算 Ch、`LEA` 三操作数加法、`ANDL/XORL` 算 Maj、Σ0(a) 跨轮流水（本轮算好下一轮 `LEA` 加进新 a）
- 消息调度：一次处理**两个连续块**（YMM 低 128 位 = 块 A，高 128 位 = 块 B）；每 4 个字一组 29 条向量指令 + K 加法 + 存栈；σ1 用 64 位右移技巧（把 32 位字复制到 64 位通道，`>>17`/`>>19` 得 ROTR，再 `VPSHUFB` 摆位）
- 块 A：16 轮为一轮循环 ×3（与调度交错发射）+ 最后 16 轮展开；块 B：16 轮一循环 ×4，复用栈上 W+K
- 栈布局：0..511(SP) 存 16 组 W+K（每组 32 字节 = 块 A 4 字 + 块 B 4 字），R14 作偏移索引，BP 作 K 表指针
- 运行时检测：自写 `cpuid`/`xgetbv`（`cpu_amd64.s`），要求 AVX2+BMI1+BMI2 且 OS 保存 YMM；**有 SHA-NI 时让位**（`detectSHA256AVX2` 返回 false）
- 早期全展开版 74 KB 实测反而慢 3%（uop cache 放不下），改成 16 轮循环后更快

### 2.2 读缓冲池（`main.go`）

- 固定 4 块 `chunkBuf`（通道容量 2 + 处理中 1 + 读取中 1），`atomic.Int32` 引用计数，最后一个 worker 用完归还；读线程与计算重叠
- 效果：256 MiB 文件 `B/op` 272 MB → ~16 MB，alloc 127 → ~32；`computeHashes` 端到端 ≈ 纯哈希核心速度

### 2.3 剪贴板解析改 O(n) 手写扫描（`main.go`）

- 原三条正则（`algo:hex` / BSD `algo (file) = hex` / 行首 hex）在 1–2 MB 病态输入上耗时 0.96–2.09 s（`(?i)` + `{0,512}` 有界重复在 Go regexp 里代价极高）
- 改为逐字节扫描：ASCII 大小写不敏感、算法名 token 2..16 字符、hex 32..128、BSD 括号 0..512 字符、非重叠起点（`minStart`）、总上限 32 条；语义与原正则等价
- 保留旧正则实现仅用于测试对拍（`safety_test.go` 中 `parseClipboardHashesRef`），`FuzzParseClipboard` 做差分验证

### 2.4 对抗性安全测试（`safety_test.go`）

- 故障注入（worker `Write` 第 1/3 次报错）：不卡死、正常线程正确、故障后缓冲池可复用
- 反压：`GOMAXPROCS=1` + `chunkSize=61` + 慢 worker，无死锁
- 泄漏：100 轮正常+3 类错误路径，goroutine 2→2、堆不增长、`os.Remove` 成功（无句柄泄漏）
- 并发：8 goroutine × 15 轮混合 chunkSize/引擎，`-race` 通过
- 边界：非对齐偏移 0..63 × 1..1001 块、直调压缩函数 1..33 块、512 MiB（2^32 bit）与 512 MiB+1 字节长度边界
- 非法参数：`chunkSize` 0/-1/-4096 返回错误不挂起；16 类畸形 CLI 参数不 panic
- 病态剪贴板 7 种 1–2 MB 输入：修复后 ≤5 ms
- Fuzz：`FuzzSHA256AVX2` 130 万次、`FuzzParseClipboard` 201 万次、`FuzzParseArgs` 149 万次、差分 Fuzz 32 万次全部通过

### 2.5 GitHub Actions 配对基准（`.github/workflows/bench-sha256.yml`）

- 触发：push 到 `exp/sha256-avx2`（paths 过滤）或手动 `workflow_dispatch`；矩阵 3×`ubuntu-latest` + 1×`windows-latest`
- 每 job 内同进程 ABCCBA 对称采样（正序+逆序，15 轮，32 MiB，关闭 GC，Linux `taskset` 绑核），输出各实现中位数和**逐轮配对比值**（中位数、p25/p75）
- OpenSSL 对比：`bench/openssl_bench.c`（EVP_Digest，预热 1 次 + 计时 3 次取中位数，只统计 EVP 耗时），Go 测试以子进程方式每轮调用它参与配对；环境变量 `OPENSSL_ia32cap=":~0x20000000"` 清 CPUID.7:EBX 的 SHA 位，强制 OpenSSL 走 AVX2 路径（runner 都有 SHA-NI，否则比的是 SHA-NI 不是 AVX2）
- 自研 AVX2 基准绕过 `detectSHA256AVX2`（有 SHA-NI 会被禁用），直接用 `sha256AVX2Digest`/`benchDigest`
- 结果发布：workflow 用 `GITHUB_TOKEN` force-push 单文件 `result.txt` 到 `bench-results-<id>` 分支（本地 `git fetch` 可读，无需 gh CLI）；本阶段结束后这些分支已删除
- 缓存：`actions/setup-go` 缓存模块/构建；额外 `actions/cache` 缓存 `~/.cache/go-build`（Linux）与 `openssl_bench` 二进制（按 `bench/openssl_bench.c` 哈希）
- 噪声：p25/p75 一般 ±0.2–0.5%；但 runner 硬件随机（采样到 AMD EPYC 7763/9V74、Intel Xeon 8370C/8573C/6973P-C/6975P-C），**只能比较同一次 job 内的比值**；同一 CPU 上二进制布局变化也能让同一实现波动 ±2.5%

### 2.6 翻译 OpenSSL AVX2 汇编（`sha256_openssl_avx2_amd64.s`）

来源与方法：
- OpenSSL 的 SHA256 x86_64 汇编不是独立文件，而是 `crypto/sha/asm/sha512-x86_64.pl` 生成的（`build.info`：`GENERATE[sha256-x86_64.s]=asm/sha512-x86_64.pl`）；Perl 脚本需 `$avx=2` 才生成 AVX2 函数；`x86_64-xlate.pl` 负责输出
- 函数 `sha256_block_data_order_avx2` 结构（**并非全展开**）：块 A 16 轮循环 ×3 + 最后 16 轮展开；块 B 8 轮循环 ×8；块 A 循环体 517 条指令（自研 512 条，逐类指令数相同）
- 写了一个一次性翻译器（临时目录，未提交）：GAS/AT&T → Plan 9，保持轮函数/调度/交错顺序/寄存器分配不变
- Go 适配：
  - 固定 Go 栈帧 `$640-32`：原 OpenSSL 的 RSP0（prologue 后 rsp）对应 Go `SP+512`；ctx/inp/end 存 `576/584/592(SP)`，块 B 循环边界存 `608(SP)`（= SP+64），每对块保存 `inp+64` 于 `616(SP)`
  - 去掉 CFI 指令、callee-saved 保存/恢复（Go ABI0 不需要）、动态栈对齐（`sub $544/and $-1024/add $448`）
  - OpenSSL 块 A 循环靠每次迭代 `%rsp -= 128` 轮转 512 字节 W+K 栈窗口；Go 不宜改动 SP → 用循环期间完全空闲的 **`%rsi`** 当窗口指针：`(%rsp)`→`(%rsi)`、`leaq -64(%rsp),%rsp`→`leaq -64(%rsi),%rsi`；`.Loop_avx2` 加载完数据后 `MOVQ SI,616(SP); LEAQ 512(SP),SI`；块 A 结束后 `MOVQ 616(SP),SI` 恢复；块 B 结束后的 ctx/end 读取按固定偏移特判
  - `vmovdqa` → `vmovdqu`（避免栈对齐假设，性能相同）
  - `cmoveq %rsp,%r12` → `LEAQ 512(SP),R13` + `CMOVQEQ R13,R12`（LEA 不改标志位，保证后面 `jbe` 用的 CMPQ 标志不被破坏）
  - 单块路径的 dummy 第二块指针 = 虚拟 RSP0（`SP+512`），在帧内可读
  - 入口按 Go 约定读 `state+0(FP)` / `data_base+8(FP)` / `data_len+16(FP)`，`end = base + len`（调用方保证 len 是 64 倍数）；收尾只 `VZEROUPPER; RET`
- 归属：`NOTICE` + `APACHE-LICENSE-2.0.txt`；文件头写明 OpenSSL 版权（2005-2026 The OpenSSL Project Authors）、作者 Andy Polyakov、Apache-2.0、修改说明

---

## 3. 实测数据汇总

### 3.1 笔记本（i5-9300H，无 SHA-NI）

- 早期：自研 AVX2 ~413–418 MB/s，stdlib ~367–371，OpenSSL ~419–425（噪声 ±5%）
- 最终翻译版 vs 自研（本地 ABCCBA，32 MiB）：ossl-asm ~432 vs ours ~409 MB/s（约 +5%，噪声大）

### 3.2 CI 第一轮变体（`e4b7eb0`）

| 变体 | EPYC 7763（base 458.5） | Xeon 8573C（base 379.9） |
|---|---:|---:|
| align32 | −3.43% | +0.13% |
| ptr（基址指针） | −0.21% | −0.08% |
| ptr-align | +1.74% | −0.24% |
| ptr8（ptr-align + 块 B 8 轮循环） | +1.99% | −0.14% |
| base vs OpenSSL | +0.07% | −2.92% |

### 3.3 CI 第二轮变体（`c7f961b`）

| 变体 | EPYC 7763（base 470.1） | EPYC 9V74（base 524.4） | Windows（base 450.7） |
|---|---:|---:|---:|
| ptr8 | −0.50% | −1.66% | −0.97% |
| align16 | −6.01% | +2.40% | −5.18% |
| schedfirst（S+3R 交错） | −2.86% | −0.41% | +2.61% |
| sf-ptr | −2.49% | −0.58% | +2.64% |
| ptr8-a16 | −0.51% | −1.54% | −1.11% |
| ptr8-na | −0.32% | −1.33% | +0.85% |
| base vs OpenSSL | +2.59% | +0.16% | — |

### 3.4 CI 最终翻译版（生产 `sha256BlockAVX2` = ossl-asm）

| Runner CPU | ours（自研） | ossl-asm（生产） | OpenSSL 子进程 | ossl-asm vs OpenSSL | ossl-asm vs ours |
|---|---:|---:|---:|---:|---:|
| Xeon Platinum 8370C | 401.4 | 403.6 | 402.9 | +0.16% | +0.46% |
| Xeon Platinum 6973P-C | 510.9 | 519.2 | 522.1 | −0.12% | +1.72% |
| Xeon Platinum 6975P-C | 490.9 | 501.6 | 504.1 | −0.49% | +2.18% |
| EPYC 7763（最终版复测） | 458.5 | 464.7 | 458.2 | +1.42% | +1.27% |
| Xeon 6975P-C（最终版复测） | 487.7 | 499.3 | 501.2 | −0.53% | +2.13% |
| Xeon 8573C（最终版复测） | 374.8 | 387.1 | 387.6 | −0.16% | +3.07% |

Windows runner（无 OpenSSL 子进程、噪声大）：ours 425 vs ossl-asm 415 MB/s（p25≈1.00，p75≈1.08，无法定论）。
结论：翻译版在所有测过的 Intel Xeon 上与 OpenSSL 自带实现持平（±0.5% 内），比自研原版快 0.5–3.1%（笔记本约 5%）；EPYC 上至少不慢。

### 3.5 理论极限（无 SHA-NI 单流 SHA-256）

- 每字节 1 轮 × 24 条轮函数指令 = 24 instr/B；消息调度两块共享摊 ~3.9 instr/B → 合计 ~27.9 instr/B
- 4-wide 前端发射下限 ≈ 7.0 cycles/byte；实测折算 ~7–8 c/b（OpenSSL 文档表：Skylake AVX2 7.70、Haswell 7.80），已贴近发射宽度极限
- SHA-NI：CI 上 Go 标准库 SHA-NI 路径 1.24–1.6 GB/s（~3.2 倍于 AVX2）；有 SHA-NI 时代码自动让位
- 多缓冲（Intel ipsec-mb 的 AVX2/AVX-512 多路）只适合多个独立流并行，单文件 SHA256 链式依赖用不上

---

## 4. 踩过的坑（按阶段）

### 4.1 算法/Go 语言层面

1. **Go regexp 病态输入性能塌方**：`(?i)` + `{0,512}` 有界重复在 1–2 MB 文本上 1–2 秒；剪贴板文本不可信 → 必须手写 O(n) 解析
2. **`io.ReadFull` 空缓冲返回 `(0,nil)`**：`chunkSize<=0` 会死循环 → 入口校验
3. **状态创建失败遗留阻塞 goroutine**：原来先起 worker 再创建状态，失败路径 worker 永久阻塞在通道 → 先创建全部状态再起线程
4. **全展开 74 KB 反而慢 3%**：uop cache 放不下；16 轮循环（~6 KB 热代码）更快
5. **缓冲池引用计数**：读线程回收缓冲时可能 worker 还在用；用 `chunkBuf` + `atomic.Int32` 引用计数，出错 worker 也必须归还

### 4.2 CI 基准设施

6. **cgo 不能出现在 `_test.go`**：Go 报 “use of cgo in test ... not supported”
7. **cgo 不能和 `.s` 同包**：把 cgo 文件移到非测试文件后，Go 又报 “package using cgo has Go assembly file” → 最终改为独立 C 程序 `bench/openssl_bench.c` 由 Go 测试子进程调用
8. **runner 有 SHA-NI**：不设 `OPENSSL_ia32cap=":~0x20000000"` 的话 OpenSSL 走 SHA-NI（1.5 GB/s），不是 AVX2；Go 标准库也会走 SHA-NI，所以 AVX2 对比要直接调用 AVX2 函数
9. **Windows runner 无 libssl 开发包**：只能跑 ours/ossl-asm/stdlib，没有 OpenSSL 子进程；且 Windows runner 噪声明显更大
10. **`git fetch` 更新 force-push 分支**：必须 `git fetch -f origin +refs/heads/...:refs/remotes/...`，否则非 fast-forward 被拒、看到旧结果
11. **PowerShell 插值坑**：`$b:result.txt` 会被当成作用域变量；`"poll $i:"` 报错；用 `${b}` / `${i}`
12. **runner 硬件随机 + 二进制布局敏感**：同一 EPYC 7763 上，第一轮 base 458.5、第二轮 base 470.1（+2.5%），因为链接进 test 二进制的变体函数变了导致 base 地址/对齐变化 → 只能信同 job 内配对，跨轮绝对数不可比
13. **本机 Windows fuzz 出现 execs 停滞后 PASS**：用旧实现对照也停在同一现象，属环境/Go fuzz 问题，不是翻译版引入；正确性靠现有测试 + 3000 次随机压力测试覆盖

### 4.3 OpenSSL 汇编翻译

14. **文件名陷阱**：OpenSSL 没有 `sha256-x86_64.pl`，SHA256/SHA512 的 x86_64 汇编都由 `sha512-x86_64.pl` 生成；本地无 `CC` 时 `$avx` 探测为 0，需要在脚本副本里强制 `$avx=2`
15. **OpenSSL 不是全展开 64 轮**：块 A 16 轮循环 ×3 + 16 轮展开；块 B 8 轮循环 ×8
16. **Go 汇编与 AT&T 操作数顺序**：两者都是 Intel 顺序的反转，**普通指令/VEX/ANDN 文本顺序与 AT&T 相同**（直接照抄操作数顺序即可）；但 **`CMPQ a,b` 在 Go 里是 `a - b`，AT&T `cmpq src,dst` 是 `dst - src`，所以 CMP 要交换操作数**（用探针函数实测确认：Go `CMPQ AX,BX; JBE` 为 `AX<=BX`）
17. **Go 助记符/寄存器名差异**：条件传送是 `CMOVQEQ`（不是 `CMOVEQ`）；64 位寄存器名是 `DX` 不是 `RDX`；标签不能以 `.` 开头（`.Loop_avx2` → `ossl_oop_avx2`，注意 `.L` 前缀去掉后跳转目标与定义必须一致）
18. **静态折算 `rsp` 偏移的第一次错误**：翻译器按线性代码追踪 delta，没考虑 `.Lavx2_00_47` 循环实际执行 3 次 → 循环后的偏移差 256 字节（`512(%rsp)` 被翻成 `832(SP)`，崩溃/错位）
19. **第二次错误（更根本）**：即使补上 delta，去掉 `lea -64(%rsp),%rsp` 后循环体每轮都访问同一组固定栈槽，而 OpenSSL 每轮读的是不同窗口（上一轮调度写出的 W+K）→ 必须保留窗口轮转。最终方案：用 `%rsi` 当虚拟 rsp（循环期间空闲），不碰真实 SP
20. **多对块时 `%rsi` 恢复值错误**：恢复时若写死从入口保存的 `inp+64`，第 2 对块开始 `inp+64` 不对 → 3 块输入死循环（1、2 块正常）。改为每对 `.Loop_avx2` 入口先 `MOVQ SI,616(SP)`，块 A 结束后从 616(SP) 恢复
21. **`cmoveq` 与后续 `jbe` 的标志位**：`cmoveq %rsp,%r12` 后面还有 `jbe .Loop_avx2` 依赖前面 `cmpq` 的标志；不能用分支替换 cmove，最终用 `LEAQ 512(SP),R13` + `CMOVQEQ R13,R12`（LEA/CMOV 不改标志）
22. **SP 不能随便动**：Go runtime 的栈回溯/抢占假设 SP 在帧内；虽然 NOSPLIT 汇编不会被异步抢占，仍避免改 SP，改用 RSI 做窗口指针，并保持 `NO_LOCAL_POINTERS`
23. **`vmovdqa` 对齐假设**：Go 栈不保证 32 字节对齐 → 全部改 `vmovdqu`（对齐时性能相同）
24. **`VINSERTI128 $1,(R12),Y0,Y0` 内存形式**：Go 汇编器支持，语义与预期一致（探针验证低 128 来自 Y0、高 128 来自内存）
25. **`CMOVQEQ R13,R12` 语义**：探针验证 Go 文本顺序是 `src, dst`（相等时 dst=src）

### 4.4 方向选择/决策

26. **PCALIGN 对齐是抽奖且 CPU 方向相反**：`PCALIGN $16` 在 EPYC 7763 上 −6%、EPYC 9V74 上 +2.4%、Windows 上 −5.2%；`PCALIGN $32` 在 EPYC 7763 上 −3.4% → 不可通用
27. **OpenSSL 式调度交错（schedfirst）单独试没用**：用我们的调度指令顺序 + OpenSSL 的 S+3R 交错，在 AMD 上反而慢 2.5–2.9%；说明 Intel 差距不是交错模式本身，需要整套调度顺序/寄存器分配一致
28. **ptr / ptr8（去变址寻址 / 块 B 8 轮循环）**：收益在噪声内或略负，未采纳
29. **5% 门槛**：用户明确“只有单一架构提升、且不到 5% 没必要”。上述变体全部未达门槛；最终走“直接翻译 OpenSSL 实现”路线（用户同意加 Apache-2.0 归属），把 OpenSSL 差距吃干净而不是继续调微排布
30. **自研 vs 翻译版的取舍**：翻译版在 Intel Xeon 上稳定快 0.5–3.1%，EPYC 上持平或略快；代价是仓库多一个 Apache-2.0 文件与 NOTICE，接受

---

## 5. 复现与操作手册

```bash
# 常规验证
go vet ./...
go test ./... -v                # 含 512 MiB 边界测试（约 8s，-short 可跳过）
go test -race -short ./...      # 需要 CGO_ENABLED=1 + gcc

# 重新生成 bench 变体汇编（只影响 benchsha256 标签下的文件）
go run sha256_avx2_gen.go

# 本地跑配对基准（无 BENCH_OPENSSL_BIN 时跳过 OpenSSL）
go test -tags benchsha256 -run TestBenchSHA256 -v -count=1 .

# 跑 Fuzz（本地 Windows 上 fuzz 执行计数可能中途停滞但会 PASS，对照旧实现同样现象）
go test -run '^$' -fuzz FuzzSHA256AVX2 -fuzztime=20s .
go test -run '^$' -fuzz FuzzParseClipboard -fuzztime=20s .
go test -run '^$' -fuzz FuzzParseArgs -fuzztime=20s .

# 触发 CI 基准：push 到 exp/sha256-avx2（改到 paths 过滤里的文件）或在 GitHub Actions 手动 dispatch
# 结果在 bench-results-linux-1/2/3、bench-results-windows-1 分支的 result.txt：
git -c http.proxy=http://127.0.0.1:49001 fetch -f origin \
  "+refs/heads/bench-results-linux-1:refs/remotes/origin/bench-results-linux-1"
git show refs/remotes/origin/bench-results-linux-1:result.txt
# 注意：这些结果分支已按用户要求清理；下次触发 bench workflow 会重新创建

# 五平台交叉编译
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /tmp/fh .
# （linux/amd64、linux/arm64、darwin/amd64、darwin/arm64、windows/amd64）
```

GitHub 推送/拉取走本机代理（foreign-web-proxy 技能）：`git -c http.proxy=http://127.0.0.1:49001 -c https.proxy=http://127.0.0.1:49001 push origin exp/sha256-avx2`。

---

## 6. 后续可做 / 未完成

- `main` 分支未合并：所有改动都在 `exp/sha256-avx2`；合并前可考虑是否 squash、是否把 `bench_*` 实验设施一起带入 main
- `bench_sha256_amd64_test.go` 仍声明并生成 ptr8/align16/schedfirst 等旧变体函数（当前基准列表只用 ours/ossl-asm/stdlib/openssl），可精简生成器或保留作后续实验
- `.github/workflows/bench-sha256.yml` 的 paths 过滤里还留着已删除的 `sha256_avx2_amd64.s`（无害）
- Windows runner 上没有 OpenSSL 子进程对比（缺 libssl 开发包）；如需可在 Windows 上用 MSYS2/MinGW 或 PowerShell 调用现成 `openssl.exe` 补充
- 翻译器脚本（把 GAS 转 Plan 9 的一次性工具）在临时目录、未提交；`sha256_openssl_avx2_amd64.s` 已是静态文件，文件头有完整来源与修改说明
- 尚未做 4 GiB 以上文件实机测试（2^32 bit 长度边界已覆盖）
- 若有新的 CPU 型号想验证，直接推一次触发 bench workflow 即可（同 job 配对比值是可靠指标）

---

## 7. 最终对抗性安全实验（新 SHA256 实现的边界）

目标：对最终生产实现（`sha256_openssl_avx2_amd64.s` 翻译版 + `sha256AVX2Digest` 状态机）做最后一轮边界对抗。

### 7.1 方法与结果

| 实验 | 方法 | 结果 |
|---|---|---|
| 压缩函数长度边界 | 直接调用 `sha256BlockAVX2`：nil、0..63 字节、非 64 倍数 64..257、块数 1..129 | **发现并修复一个真实边界缺陷**（见 7.2）；修复后全部通过 |
| 保护页（Windows） | `VirtualAlloc` 分配 3 页，前后 `VirtualProtect(PAGE_NOACCESS)`；中间页放数据/state | 通过，无越界读写 |
| 保护页（Linux/macOS） | `mmap` 3 页 `PROT_NONE`，中间 `mprotect(PROT_READ|PROT_WRITE)` | 已交叉编译验证，待 CI 实跑 |
| 摘要保护页穷举 | 长度 0..4096 全部末尾紧贴尾部保护页（起点覆盖所有 0..63 非对齐偏移）；页首起始；多种切分 + 零长度写入 | 全部与标准库一致，无越界读 |
| 直接压缩保护页 | 1..64 块数据末尾贴保护页 / 页首贴保护页；state 紧贴前/后保护页；短/非倍数贴保护页 | 全部通过（state 读写恰好 32 字节） |
| 摘要切分穷举 | 0..200 字节所有二段切分（约 2 万种）+ 逐字节写入 + 零长度写入穿插 + 中途/重复 Sum | 全部与标准库一致 |
| Reset / Sum 契约 | 陈旧缓冲 Reset、调用方缓冲写入后篡改、Sum 追加前缀、修改 Sum 返回值、Sum 后继续写、空摘要、Write 返回值 | 全部通过 |
| 并发回溯/GC 压力 | 4 goroutine 反复哈希 256 KiB（含中途 Sum）；主线程循环 `runtime.Stack(all=true)` + `runtime.GC` 300 ms | 全部正确，无崩溃/回溯异常 |
| 汇编静态审计 | 解析所有 `(SP)` 偏移；反汇编确认 BP 保存/恢复 | 所有 SP 偏移 64..623（帧 640），最大写 616+8=624 < 640；`PUSHQ BP; MOVQ SP,BP` 序言 + `ADDQ $640,SP; POPQ BP; RET` 收尾自动恢复 BP |
| 测试编译/竞态 | `go vet`、`go test ./...`、`go test -race -short ./...`、跨平台 `go test -c` | 全通过；linux/amd64、darwin/amd64、darwin/arm64、windows/amd64 均 exit=0 |
| Fuzz | 强化 `FuzzSHA256AVX2`（中途 Sum、零长度写入、新种子）；20 s | PASS，153,956 execs / 30 interesting；本机 Windows fuzz 执行计数仍会中途停滞（旧实现同样，环境问题） |

### 7.2 发现并修复的边界缺陷

**现象（修复前探针实测）**：
- `sha256BlockAVX2(&h, nil)`（len=0）→ `signal 0xc0000005 addr=0x0`，访问空指针崩溃（`sha256_openssl_avx2_amd64.s:212`）。
- `sha256BlockAVX2(&h, make([]byte, 1))` / len=63 → state 被修改（输出随机值），实际把输入按 128 字节处理并越界读取。
- 一般地，非 64 倍数长度会越界读到下一个 128 字节边界（如 len=65 读 128 字节）。

**根因**：OpenSSL 原函数假设块数 > 0 且长度为 64 字节倍数（其调用方保证），翻译时保持了该假设，入口无校验；生产摘要路径（`Write`/`Sum`）确实只传 64/128 的倍数，所以生产路径不会触发，但内部函数契约不设防，属于潜在越界读风险（未来调用方误用即崩溃/读越界）。

**修复**：在 `sha256_openssl_avx2_amd64.s` 入口加 3 条指令：
```asm
MOVQ data_len+16(FP), DX
ANDQ $-64, DX        // 只保留完整 64 字节块
JZ ossl_done_avx2    // len < 64：不读输入、不改 state，VZEROUPPER; RET
```
并在文件头注释与 `sha256_avx2_amd64.go` 声明注释写明边界语义：`len(data)` 向下取整到 64 的倍数，不足 64 字节不做任何事。每次调用只多 2 条指令（约 1 cycle），生产按 4 MiB 块调用，开销可忽略。

**回归测试**：`TestSHA256AVX2BlockBoundary`（nil/短输入无操作、非倍数向下取整、块数 1..129）、`TestSHA256AVX2GuardPageDirect`（短/非倍数贴保护页不越界读）。

### 7.3 其他边界检查结论

- 摘要状态机对 padding 边界（55/56/57/63/64/65/119/120/127/128/129）、任意二段切分、逐字节写入、零长度写入、中途/重复 Sum、Reset 陈旧数据、调用方缓冲篡改、Sum 前缀/返回值独立全部正确。
- 汇编内部使用 BP 作 K 表/循环指针，但 Go 汇编器自动生成 `PUSHQ BP; MOVQ SP,BP` 序言与 `ADDQ $640,SP; POPQ BP; RET` 收尾，调用者 BP 被恢复；函数为 NOSPLIT 且不含安全点，Go 异步抢占明确排除汇编函数（`FuncFlagAsm`），回溯用 PC/SP+funcspdelta 而非当前 BP，并发 `runtime.Stack` + GC 压力测试通过。
- 汇编所有栈访问都在 640 字节帧内（偏移 64..623），dummy 块指针 `SP+512..575` 与 ctx `SP+576` 不重叠，且读取发生在写入窗口之前。
- 剩余假设：`sha256AVX2Digest` 与标准库 `hash.Hash` 一样不支持同一实例并发使用（不同实例并发安全，已测）；零值 `sha256AVX2Digest` 需先 `Reset`（与标准库 digest 一致，`newSHA256Native` 已调用）；消息长度上限为 SHA-256 规范上限 2^61−1 字节，`len<<3` 对合法范围不会溢出。

新增/修改文件：`sha256_openssl_avx2_amd64.s`（入口保护 + 注释）、`sha256_avx2_amd64.go`（声明注释）、`sha256_avx2_amd64_test.go`（4 个新测试 + 强化 Fuzz）、`sha256_guardpage_amd64_test.go`、`guardpage_windows_test.go`、`guardpage_unix_test.go`。
