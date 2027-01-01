# SHA-2 AVX2 与端到端优化归档（原 exp/sha2-avx2-opt）

> 封存日期：2026-12-29（北京时间）
> 最后更新：2026-12-30（P1、P2、P3 完成，合并前文档/审计/测试收尾完成）
> 分支基线：`b996d55`（本文档提交只增加文档）；基线 `main` 为 `2b992a1`
> 状态：**已合入 `main` 并归档**（整理后的 5 个目标提交见 §2，随 `v1.3.2` 发布）；原实验分支 `exp/sha2-avx2-opt` 已删除，本地留有备份分支 `backup/exp-sha2-avx2-opt-20261230`，旧实验分支 `exp/sha2-avx2` 本地仍存在；结论见 `main` 的 `docs/DEVELOPMENT.md`，原始 CI 基准输出归档在 `bench-results` 分支。**本文档仅作优化过程与负优化避坑归档，不再维护待办**；P1（`compute.go` 争用实验，§5.1）、P2（小文件/CLI 端到端验证，§5.2）与 P3（汇编对齐收尾，§5.3）均已完成。

## 1. 结论速览

- **汇编层定案（保留 LEA）**：保留补丁 A（SHA-256 动态 64B 栈窗口对齐）、`SI +128 / +256` 偏置、死代码清理与 OpenSSL 原版 `LEAL/LEAQ` 轮函数加法；**放弃 `ADDL/ADDQ` 改写**。
  - 单变量实验（EPYC 7763，Zen 3）：`ADD` 版相对 OpenSSL 为 SHA-256 −2.55% / SHA-512 −4.14% / SHA-384 −3.80%；回退 `LEA` 后翻转为 **+1.22% / +1.75% / +1.75%**。
  - Zen 4、Xeon 上 `LEA` 与 `ADD` 基本持平或略好，无回退。
- **MD5 不改汇编**：Go 1.27 `crypto/md5` 相对 OpenSSL 稳定落后约 0.5–1.8%（多为 ~1%，4.1.1 下 −1.0%），同一档。
- **端到端第一波已落地**：
  - `compute.go` 接收 `fileSize` 并裁剪读缓冲池（小文件不再白分配/清零 16 MB）；
  - `app.go` 剪贴板读取/解析与哈希计算并发，剪贴板含未预置算法时再补算；
  - `BenchmarkComputeHashes` 默认跑 64 MiB / 256 MiB 两档 × single-sha256/default3 × hot/cold；
  - `bench/openssl_bench.c` 支持 `sha256|sha384|sha512|md5`，Go 侧新增 SHA-384/SHA-512/MD5 ABCCBA 25 轮配对基准。
- **后续重点**：P1–P3 已完成并归档（§5.1 维持默认参数；§5.2 验证 `fileSize` 裁剪与剪贴板并发；§5.3 三处 `PCALIGN $32` 收尾 JCC Erratum）；P4（AVX-512VL / SHA-512 ISA 扩展）暂不做（仅作备选归档，见 §5.4）；P5 收尾见 §5.5。

## 2. 分支提交与最终代码状态

说明：下表保留为 `exp/sha2-avx2-opt` 实验过程记录（供 §5 历史提交引用；删除原实验分支后旧哈希可能不在 `main` 上）。整理合入 `main` 的 5 个目标提交（按时间顺序）：`d14d083`（SHA-256/512 AVX2 汇编优化与 PCALIGN）、`374f19f`（按 fileSize 裁剪读缓冲池）、`c4e40a6`（剪贴板并发与缺失算法补算）、`a15797a`（基准设施与 CI 工作流）、`3ab0056`（文档与 P5 清单）。

提交列表（`main..HEAD`，按时间顺序）：

| Commit | 说明 |
|---|---|
| `22ebfa1` | 补丁 A：SHA-256 动态 64B 窗口对齐（元数据移到 `0..47(SP)`，窗口 `[S-448,S+64)`，帧仍 `$640`）；删除 6 条死 `eb00` 与 SHA-256 收尾死 `LEAQ` |
| `1c981ab` | 补丁 B1：SHA-256 `SI+128` 偏置（热循环读入 disp8，净省 48B）+ 240 条 `LEAL→ADDL`（已由 `097fe73` 回退） |
| `e9f297e` | 补丁 B2：SHA-512 `SI+256` 偏置（读省 50B/写多 26B，净省 24B）+ 230 条 `LEAQ→ADDQ` 及 Windows 10B 垫片（已由 `097fe73` 回退） |
| `e3a3724` | 注明垫片依赖 Windows/go1.27.5 布局（该垫片现已随回退移除） |
| `23d1949` | `ci.yml` / `bench-sha256.yml` 加入 `exp/sha2-avx2-opt` 触发分支 |
| `90403c0` | 基准尺子：`openssl_bench.c` 多算法参数、`TestBenchSHA384/SHA512/MD5`、`BenchmarkComputeHashes`、平台冷缓存辅助 |
| `e61697a` | `BenchmarkComputeHashes` 不再 `taskset` 绑单核 |
| `097fe73` | **单变量实验并定案**：保留 A/偏置/死代码清理，仅回退 `ADD→LEA` 并去掉 Windows 10B 垫片 |
| `37cf093` | bench 工作流注释（runner 型号以 lscpu 为准）并重采样 |
| `ab02c1a` | `compute.go`：按 `fileSize` 裁剪读缓冲池；新增 `TestReadBufferPlan` |
| `3785c00` | `app.go`：剪贴板读取与哈希计算并发，缺算法页缓存热补算 |
| `d692719` | `BenchmarkComputeHashes` 增加 64/256 MiB 两档 |
| `b996d55` | 去掉工作流里的 `BENCH_COMPUTE_MIB=64`，Linux 也跑两档 |
| `5bcb8f4` | P3：SHA-256 块 B 循环头 `PCALIGN $32`；`sha256AuditSpec()` 放行 `PCALIGN`，Windows/Linux objdump 复核与 ABCCBA 无回退 |
| `c89f92a` | P3：SHA-512 块 A 结束 `cmp+je` 与外层回边 `JBE` 前 `PCALIGN $32`；`sha512AuditSpec()` 放行 `PCALIGN`，objdump 复核与 ABCCBA 无回退 |

最终生效的代码要点：

- `internal/hashing/sha256_openssl_avx2_amd64.s`：动态 64B 对齐窗口 + `SI+128` 偏置 + 删除死 JMP/死 LEAQ + 块 B 循环头 `PCALIGN $32`；轮函数保持 `LEAL`。
- `internal/hashing/sha512_openssl_avx2_amd64.s`：`SI+256` 偏置（`LEAQ 128(R13),SI`，尾段 `-256`，`LEAQ 896(SI),BP`）+ 删除死 JMP + 块 A 结束 `CMPQ+JE` 与外层回边 `JBE` 前 `PCALIGN $32`；轮函数保持 `LEAQ`；无额外垫片。
- `internal/hashing/asm_adversarial_amd64_test.go`：审计白名单同步（重新允许 `LEAL`，`siWrites`/`bpWrites`/`allowLEAQ` 更新，`sha256AuditSpec`/`sha512AuditSpec` 放行 `PCALIGN`）。
- `compute.go`：`computeHashes(path, fileSize, names, chunkSize, newState)`；`fileSize < 0` 为未知走默认 `4 × chunkSize`；否则 `bufSize = min(chunkSize, max(fileSize,1))`、`bufCount = min(4, ceil(fileSize/bufSize))`（至少 1）。
- `app.go`：后台 goroutine 读剪贴板 + 解析；先算请求/默认算法；收剪贴板结果后若有未预置算法（如 `sha1:xxxx`）再调用 `computeHashes` 补算并追加结果。
- `bench_compute_test.go`：64/256 MiB 默认两档（`BENCH_COMPUTE_MIB` 可覆盖为单档）；冷文件仅 `linux/amd64` 用 `posix_fadvise(DONTNEED)` 驱逐页缓存，其它平台 `b.Skip`。
- `bench/openssl_bench.c`：`./openssl_bench [sha256|sha384|sha512|md5] [MiB]`，兼容旧 `[MiB]` 用法。
- `NOTICE` / 文件头 / `docs/DEVELOPMENT.md` 已同步到当前代码状态。

## 3. 实测数据摘要（CI 与本地）

### 3.1 配对基准（CI；OpenSSL 3.5.5 历史数据；LEA 最终版）

| CPU | SHA-256 AVX2 / OpenSSL | SHA-384 / OpenSSL | SHA-512 / OpenSSL | MD5 Go / OpenSSL |
|---|---|---|---|---|
| EPYC 7763（Zen 3） | +1.22% ~ +1.88% | +1.75% ~ +1.85% | +1.75% ~ +1.85% | −0.9% ~ −1.0% |
| EPYC 9V45 / 9V74（Zen 4） | +0.5% ~ +2.1% | +0.3% ~ +1.1% | +0.2% ~ +1.1% | −0.9% ~ −1.0% |
| Xeon 8573C / 6975P-C | 约 ±1%（多数持平） | 约 ±1% | 约 ±1%（−0.8% ~ +0.1%） | −0.5% ~ −1.8% |

> 2027-01 起 `bench-compare.yml` 改为从源码构建 OpenSSL `openssl_version`（默认 4.1.1）；EPYC 7763 对比 4.1.1 复测：SHA-256 −0.4%、SHA-384 −1.8%、SHA-512 −1.8%、MD5 −1.0%。上表为切版前的 3.5.5 历史数据。

补充：所有 CI Linux runner 的 SHA-NI 均为 true，真实生产路径的 SHA-256 会走 Go 标准库（约 1.36–2.02 GB/s）；`ossl-asm` 列是直接测 AVX2 压缩函数的对照值。

### 3.2 `BenchmarkComputeHashes`（run 15；64/256 MiB hot）

| Runner（4 vCPU = 2 物理核 × 2 SMT） | 64MiB single | 256MiB single | 64MiB default3 | 256MiB default3 |
|---|---|---|---|---|
| Xeon 8573C | 1496.9 MB/s | 1527.0 MB/s | 545.3 MB/s | 556.0 MB/s |
| EPYC 9V45 | 2021.4 MB/s | 2093.3 MB/s | 893.4 MB/s | 921.1 MB/s |
| EPYC 9V74 | 1499.5 MB/s | 1787.0 MB/s | 673.3 MB/s | 687.9 MB/s |
| Windows runner | 1717.5 MB/s | 1774.5 MB/s | 739.7 MB/s | 739.9 MB/s |

- 256 MiB 普遍比 64 MiB 快约 2–3%（16 MB 缓冲分配/清零的首帧成本被摊薄）；64/256 MiB 都 > 4×4 MB，缓冲池仍走默认 4 块，`fileSize` 裁剪收益主要在小文件。
- `default3` 明显低于单算：runner 实际只有 2 个物理核（4 SMT），读线程 + 3 算法工作线程 = 4 个 goroutine 抢 2 核；这是后续 `compute.go` 争用实验的入口。
- 冷文件（Linux）数值 200–560 MB/s 波动较大：Xeon 64/256 cold single 507→413、default3 446→418；EPYC 9V45 single 562→425、default3 559→427；EPYC 9V74 single 231→312、default3 205→269。冷读基本 I/O 受限，5x 迭代下噪声大，只作趋势参考。

### 3.3 本机 i5-9300H（Windows，无 SHA-NI）参考

- SHA-512 生产 ~629–641 MB/s（stdlib ~550–554，+13.6% ~ +16.8%）；SHA-384 ~630–633（stdlib ~554，+14.6%）；MD5 Go ~775 MB/s；SHA-256 AVX2 ~426–431（stdlib ~371–375）。
- Windows 上 CI 不跑 OpenSSL 子进程；本地数值受频率噪声影响大。

## 4. 已知遗留与注意事项

1. **JCC Erratum 对齐（P3 已收尾；GNU objdump 复核 Windows/Linux 产物）**：手写汇编不会被 Go 汇编器自动加 JCC padding（`ctxt.IsAsm` 时 `padJumpsCtx=0`），需手工 `PCALIGN $32`：
   - SHA-256：块 B 循环头对齐后，尾部 `cmp+jae` 融合对 `[16,27)`、外层 `jbe` `[16,22)`；
   - SHA-512：块 A 结束 `cmp+je` 融合对 `[0,11)`（每 256B 一次）、块 B 尾 `cmp+jae` 融合对 `[19,30)`、外层 `jbe` `[0,6)`；Windows/Linux 布局一致；
   - 仅为性能对齐问题（JCC Erratum），不影响正确性；复核细节见 §5.3。
   - 既存入口布局（未处理）：Go 自动插入的栈增长检查 `cmp+jbe` 在 Windows 产物 `[22,32)`（结束于 32B 边界，按 Go 的 `>=` 口径贴线）；Linux 入口手写 `ANDQ $-64; JZ` 融合对 `[30,40)` 跨界。
2. **CI runner 不是 4 物理核**：lscpu 显示 `CPU(s)=4, Thread(s) per core=2, Core(s) per socket=2`；解读 `default3` 吞吐时务必按 2 物理核 + SMT 考虑。
3. **冷文件基准噪声**：`posix_fadvise(DONTNEED)` 在 CI 上冷热波动大（偶现 default3 cold 高于 single cold），5x 迭代偏少；后续可增加迭代或单独测量。
4. **OpenSSL 版本差异**：早期 CI Ubuntu 用自带 OpenSSL 3.5.5，本地为 4.1.1；2027-01 起 `bench-compare.yml` 改为从源码构建 `openssl_version`（默认 4.1.1，与本地一致）。3.1 表格为 3.5.5 历史数据；不同版本绝对值不可混用，跨次比较只看同 job `PAIR` 比值。
5. **分支历史包含实验性 ADD 提交与回退提交**（`1c981ab`/`e9f297e` → `097fe73`）；合并 `main` 前可考虑 squash/reorder 成干净提交，或保留历史并在 merge commit 说明。
6. `docs/DEVELOPMENT.md` 的表格仍是 i5-9300H + OpenSSL 4.1.1 基线；已在性能表补 CI 多 CPU 实测表（Zen 3/4、Xeon）并链接本文档。

## 5. 优化记录与归档状态

### 5.1 P1：`compute.go` 多算法争用拆解（✅ 已完成 2026-12-30；结论：维持默认 `chunkSize=4MB` / 每算法通道容量 2 / 缓冲池 4 块，不内联、不启用读盘提示或 mmap）

- **实验方法**：临时为 `computeHashes` 增加内部 `computeOptions`（`chunkSize`/`channelCap`/`bufCount`/`dispatchSize`/`inlineWorker`/`readMode`）与 build-tag `benchsha256` 的 `TestBenchComputeTune*`，同进程 ABBA 配对（每轮 base→var→var→base，取逐轮比值中位数抵消频率漂移），并在 bench-sha256 工作流 CI 跑 run 17（4 runner：`linux-1/3` = EPYC 9V45，`linux-2` = EPYC 9V74，`windows-1` = EPYC 9V74；Linux 含 `posix_fadvise` 冷文件，Windows 无冷文件；每项 3 轮）。实验代码与开关在确认无收益后已移除；run 17 的 `TUNE` 原始行仍保留在 `bench-results` 分支历史中。
- **实验 A（缓冲与领先窗口）**：
  - 全矩阵 `chunkSize ∈ {512K,1M,2M,4M}` × `channelCap ∈ {1,2}` × `bufCount ∈ {2,3,4}` 在本地 i5-9300H 跑过；CI 复测候选子集（512K/1M/2M cap2/buf4、2M cap1/buf2、4M cap1/buf3，外加“4MB 顺序读 + 512K/1M 子切片分发”）。
  - 64 MiB `single-sha256`：1–2 MiB 分块在 4 个 CI runner 上约 +2–4%（缓冲池 16MB→4–8MB 的分配/清零与首块延迟被摊薄）；256 MiB 时收敛到 ±1%。
  - `default3`：无一致收益（1 MiB 在 linux-1/3/windows 为 +1.8%~+8.6%，但 linux-2（9V74）为 −5.5%；256 MiB 约 −1%）；4M/cap1/buf3、2M/cap1/buf2 在 9V74 上出现 −2%~−10% 回退。
  - 4MB 顺序读 + 512K/1M 子切片分发：单算法与 default3 均无收益（多为 −1%~−3%，linux-2 的 64MiB default3 为 −6%~−10%），放弃。
  - 本地 i5-9300H（无 SHA-NI，8MB L3）：64MiB single-sha256 小分块约 0~3% 优势（噪声内）；default3 受功耗/温度抖动大，无超噪声稳定收益。
  - **结论**：维持 `chunkSize=4MB`（CLI 默认 `-b 4` 不变）、通道容量 2、缓冲池 4 块；用户仍可用现有 `-b` 调小块大小。
- **实验 B（读线程内联最快算法，4→3 活跃线程）**：
  - CI 上 default3 的 inline-md5 / inline-sha256 / inline-sha512 均无收益：64MiB 多数 −2%~−10%（Windows −7%~−10.5%）；256MiB 混合 −8%~+5.6%，仅 inline-sha256 在 256MiB 略 +0.6%~+5.6%。
  - 本地 i5-9300H 64MiB：inline-md5 +0.1%、inline-sha256 −5.5%（SHA256 最慢，读线程反成瓶颈）、inline-sha512 +1.0%（噪声内）。
  - **结论**：不启用读线程内联，保留每算法独立工作 goroutine。
- **实验 C（读盘提示 / mmap 零拷贝）**：
  - Linux `POSIX_FADV_SEQUENTIAL` / Windows `FILE_FLAG_SEQUENTIAL_SCAN`：热文件 −0.8%~+1.5% 无收益；Linux 冷文件 3 轮噪声大（正负皆出现，linux-2 有 −23%/+57% 离群），无稳定收益。
  - `mmap` / `CreateFileMapping`：Linux 热文件 ±2%（噪声内）；Windows `single-sha256` 约 −45%（900 vs 1650 MB/s，页错误成瓶颈），default3 −12%~−46%；Linux 冷文件同样被噪声淹没、无稳定收益；本地 i5 Windows `mmap` −11%~−21%。
  - **结论**：保留 `os.Open` + `ReadFull` 复用缓冲，不引入平台读盘提示或 mmap（避免额外页错误、截断 `SIGBUS`/映射生命周期风险与跨平台差异）。

### 5.2 P2：小文件/CLI 端到端验证（✅ 已完成 2026-12-30）

- **方法**：分别编译改动前 `37cf093`（固定 4×4 MB 缓冲、剪贴板串行）与当前代码（`fileSize` 裁剪 + 剪贴板并发），ABBA 交替配对、取中位数；测进程启动到退出的 CLI 墙钟耗时。纯计算场景传 `-nopause -noclipboard`，剪贴板场景不传 `-noclipboard`。
  - Windows 本机：i5-9300H（无 SHA-NI），Go 1.27.5；非管理员无法清空 standby list（32 GB 内存下挤缓存也不可行），只测热文件。
  - WSL2 Debian：Linux/amd64（8 vCPU，ext4），冷文件用 `posix_fadvise(POSIX_FADV_DONTNEED)` 驱逐页缓存。
  - 新增可复用的 `BenchmarkCLI`（`bench_cli_test.go`，`-tags benchsha256`，10 KB / 1 MB / 256 MiB 热/冷，冷文件仅 linux/amd64）；`BENCH_CLI_BIN` 可指定旧版二进制做前后对比。
- **CLI 端到端（Windows，默认三算法，中位数）**：

  | 场景 | 旧（`37cf093`） | 新（当前） | 差异 |
  |---|---|---|---|
  | 10 KB 热，不读剪贴板 | 70.05 ms | 67.96 ms | −2.09 ms（−3.0%） |
  | 1 MB 热，不读剪贴板 | 70.83 ms | 71.16 ms | +0.33 ms（噪声内） |
  | 256 MiB 热，不读剪贴板 | 806.7 ms | 815.2 ms | +8.5 ms（+1.1%，噪声内） |
  | 10 KB 热，剪贴板被占用 200 ms | 256.5 ms | 220.9 ms | −35.6 ms（−13.9%） |
  | 256 MiB 热，剪贴板被占用 200 ms | 1015.3 ms | 825.0 ms | −190.3 ms（−18.7%） |
  | 256 MiB 热，正常剪贴板 | 829.9 ms | 820.0 ms | −9.9 ms（噪声内） |

- **CLI 端到端（WSL2 Linux，默认三算法，中位数；部分档位重复跑过一次，列出“第一次 / 重复”）**：

  | 场景 | 旧（`37cf093`） | 新（当前） | 差异 |
  |---|---|---|---|
  | 10 KB 热，不读剪贴板 | 4.65 / 4.38 ms | 3.12 / 2.90 ms | −1.5 ms（−33%） |
  | 1 MB 热，不读剪贴板 | 7.90 / 10.05 ms | 6.42 / 8.11 ms | −1.5 ~ −1.9 ms（−19%） |
  | 256 MiB 热，不读剪贴板 | 675 / 753 ms | 657 / 804 ms | 无稳定差异（±3–7% 噪声） |
  | 10 KB 冷，不读剪贴板 | 5.13 / 5.68 ms | 3.08 / 3.52 ms | −2.1 ms（−35~−40%） |
  | 1 MB 冷，不读剪贴板 | 9.16 / 11.93 ms | 7.55 / 8.68 ms | −1.6 ~ −3.2 ms（−18~−27%） |
  | 256 MiB 冷，不读剪贴板 | 756 / 696 ms | 695 / 719 ms | 无稳定差异（±3–8% 噪声） |
  | 模拟 `wl-paste` 延迟 200 ms，10 KB | 208.4 ms | 206.4 ms | −2.0 ms |
  | 模拟 `wl-paste` 延迟 200 ms，1 MB | 211.1 ms | 207.5 ms | −3.6 ms |
  | 模拟 `wl-paste` 延迟 200 ms，256 MiB | 869 / 1057 ms | 675 / 790 ms | −194 / −267 ms（延迟被完全隐藏） |

- **进程内 `computeHashes` 对照（Windows，默认三算法，`-benchmem`；10 KB/1 MB 为 5×200 次中位数）**：

  | 文件 | 旧耗时 | 新耗时 | 旧分配 | 新分配 |
  |---|---|---|---|---|
  | 10 KB | 1.44 ms | 0.22 ms | 16.78 MB | 13.4 KB |
  | 1 MB | 4.52 ms | 3.67 ms | 16.78 MB | 1.05 MB |
  | 256 MiB | 0.80 s | 0.87 s | 16.78 MB | 16.78 MB |

  （`256 MiB` 仅 3 次，波动大；两版同为 4×4 MB 缓冲，符合预期。）

- **结论**：
  - `fileSize` 裁剪在函数级收益显著（10 KB 分配 16.78 MB → 13 KB、耗时约 1/6；1 MB 分配 16.78 MB → 1.05 MB、耗时 −20%）；CLI 端到端在 Windows 上被进程启动 + 文件打开固定开销（约 65 ms）淹没，10 KB 仅 −2 ms、1 MB/256 MiB 在噪声内；Linux 固定开销约 3 ms，10 KB/1 MB 端到端可见 −19~−34%。256 MiB 两版同为 4×4 MB 缓冲，端到端无差异符合预期。
  - 剪贴板并发：Windows 剪贴板被占用（重试）与 Linux `wl-paste` fork 延迟（均 200 ms）场景下，256 MiB 的延迟被完全隐藏（−190~−267 ms）；小文件因计算时间远小于延迟，收益约为省下的计算时间（2–4 ms）。正常无延迟剪贴板与旧版无实质差异。
  - 冷文件仅能在 Linux 侧可靠制造（`posix_fadvise`），Windows 侧只测热文件（与 `bench_compute_cold_*` 仅 linux/amd64 支持冷文件一致）。

### 5.3 P3：汇编对齐收尾（✅ 已完成 2026-12-30）

- **SHA-256 块 B `PCALIGN $32`**（`5bcb8f4`）：在 `ossl_ower_avx2` 循环头前加 `PCALIGN $32`（只影响块 B）；循环体固定 795 B，头对齐后末尾 11 B `cmp+jae` 融合对落在 `[16,27)`，`PCALIGN` 在循环外只执行一次。`sha256AuditSpec()` 同步放行 `PCALIGN`；GNU objdump 复核 Windows/Linux 产物：块 B 循环头 `mod32=0`、尾部 `cmp+jae` 融合对 `[16,27)`、外层 `jbe` `[16,22)`，未踩线。
- **SHA-512 块 A 结束 `cmp+je` 与外层回边**（`c89f92a`）：待办原注明“每 256B 一次，可不处理”，本次一并收尾。在块 A 结束 `CMPQ+JE` 前加 `PCALIGN $32`（融合对从 32B 边界开始，`[0,11)`；原 Windows 产物为 `[22,33)` 跨界，Linux 原本为 `[17,28)` 安全）；该 +10 B 填充会让后续整体后移、外层回边 `JBE` 落到 `[27,33)` 跨界，故在 `JBE ossl_loop_avx2` 前再加 `PCALIGN $32`（`[0,6)`）。块 B 尾 `cmp+jae` 融合对落在 `[19,30)` 仍安全；Windows/Linux 从对齐点起布局一致。`sha512AuditSpec()` 同步放行 `PCALIGN`。
- **本机 i5-9300H ABCCBA**（Windows，无 SHA-NI，同进程 25 轮旧 vs 新、32 MiB；旧版为改动前汇编临时改名复制）：
  - SHA-256：`old/new` 中位数 0.9698（新快约 3.0%，p25=0.9507 / p75=1.0158）；
  - SHA-512：`old/new` 中位数 0.9921（新快约 0.8%，p25=0.9720 / p75=1.0328）；
  - 均在噪声内或略正，无回退，保留 `PCALIGN`（测量时本机绝对吞吐受频率影响偏低：SHA-256 ~350–390 MB/s、SHA-512 ~530–595 MB/s，只看同轮比值）。
- **既存入口布局（非 P3 范围）**：复核顺带确认入口处 Go 自动插入的栈增长检查 `cmp+jbe` 在 Windows 产物为 `[22,32)`（结束于 32B 边界，按 Go 编译器 `>=` 口径属贴线），Linux 入口手写 `ANDQ $-64; JZ` 融合对为 `[30,40)` 跨界；两者每次压缩函数调用仅执行一次，本次未改。
- `docs/DEVELOPMENT.md` 性能表已补 AMD Zen 3/4 与 Xeon 的 CI 实测（§3.1 数据）。

### 5.4 P4：更高上限（另开分支）（暂不做，仅作备选归档）

> 受冷文件 I/O、默认三算法 MD5 墙与本地无 AVX-512/SHA-512 ISA 硬件限制，当前无计划实施。

- **AVX-512VL（256-bit YMM）SHA-512**：`VPRORQ` + `VPTERNLOGQ $0x96`，针对 Xeon 8573C/6975P/8370C 与 Zen 4/5；单算 SHA-512 预计 +7–10%，但 `default3` 很快会撞上 MD5 墙（~625 MB/s），不要高估整体收益。
- **SHA-512 ISA 扩展**（`vsha512rnds2`/`msg1`/`msg2`）：面向 Arrow Lake / Lunar Lake 的零依赖硬件路径翻译。
- SHA-256 AVX-512VL 对无 SHA-NI 的 Skylake-X/Cascade Lake 作为备选。
- MD5 已确认无需自写汇编（除非未来把 `default3` 瓶颈压到 MD5 才重新评估）。

### 5.5 P5：合并收尾清单（已归档）

- [x] 决定是否 squash/reorder 实验提交：已整理为 5 个目标提交合入 `main`（`d14d083`、`374f19f`、`c4e40a6`、`a15797a`、`3ab0056`），去掉 ADD→LEA 往返噪音；
- [x] 全部约束复跑：`go vet ./...`、`go test ./...`、`go test -run TestASM -v ./internal/hashing`、`go test -race ./...`、`go test -tags purego ./...`、`GOAMD64=v1/v2/v3`、linux/amd64 与 darwin/arm64 交叉构建（2026-12-30 本轮已全部通过）；
- [ ] CI & Release 与 Bench 工作流绿：`v1.3.2` tag 的 CI & Release 已通过；Bench 工作流改为手动触发后未核实，待在 GitHub Actions 查看（§5.3 的 Windows/Linux GNU objdump 与 ABCCBA 已在本地完成，见 §5.3）；
- [x] 核对 `NOTICE`、汇编文件头、`docs/DEVELOPMENT.md` 与最终代码一致（2026-12-30 已补齐 `PCALIGN $32` 说明并切换 `bench-sha256.yml` 为仅手动触发）；
- [x] 分支清理（2026-12-30）：原 `exp/sha2-avx2-opt` 已删除，本地留有备份分支 `backup/exp-sha2-avx2-opt-20261230`；原 `bench-results-*` 四个分支已合并为单一 `bench-results` 分支（`linux-1/2/3.txt`、`windows-1.txt`）；旧实验分支 `exp/sha2-avx2` 本地仍存在（远端无）。

## 6. 常用命令

```bash
# 正常测试与竞态
go vet ./...
go test ./...
go test -race ./...

# 基准（需 -tags benchsha256）
go test -tags benchsha256 -run 'TestBench(SHA256|SHA384|SHA512|MD5)$' -v -count=1 ./internal/hashing
go test -tags benchsha256 -run '^$' -bench '^BenchmarkComputeHashes$' -benchtime=5x -v .

# 只跑某个规模（默认 64 与 256 两档）
BENCH_COMPUTE_MIB=64 go test -tags benchsha256 -run '^$' -bench '^BenchmarkComputeHashes$' -benchtime=5x -v .

# CLI 端到端基准（10 KB / 1 MB / 256 MiB 热/冷；冷文件仅 linux/amd64）
go test -tags benchsha256 -run '^$' -bench '^BenchmarkCLI$' -benchtime=10x -v .
# 指定旧版二进制做前后对比
BENCH_CLI_BIN=/abs/path/to/file-hasher-old go test -tags benchsha256 -run '^$' -bench '^BenchmarkCLI$' -benchtime=10x -v .

# Linux/Windows 反汇编复核（go1.27.5 的 go tool objdump 解不了 RORXL，使用 GNU objdump）
go test -c -o /tmp/hashing.test ./internal/hashing
objdump -d -M intel --insn-width=16 <start> <stop> /tmp/hashing.test
```

## 7. 关联文件

- `internal/hashing/sha256_openssl_avx2_amd64.s`、`sha512_openssl_avx2_amd64.s`
- `internal/hashing/asm_adversarial_amd64_test.go`
- `compute.go`、`app.go`、`bench_compute_test.go`、`bench_compute_cold_*_test.go`、`bench_cli_test.go`
- `internal/hashing/bench_sha256_amd64_test.go`、`bench_sha512_md5_amd64_test.go`
- `bench/openssl_bench.c`、`.github/workflows/bench-sha256.yml`、`.github/workflows/ci.yml`
- `docs/DEVELOPMENT.md`、`NOTICE`
- 基准结果分支：`bench-results`（`linux-1/2/3.txt`、`windows-1.txt`；run 15 对应 `b996d55`）
