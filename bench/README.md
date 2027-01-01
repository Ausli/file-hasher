# bench/ — 对比基准脚本、结果与参考实现（`compare-baselines` 分支）

本分支集中保存对比基准相关的脚本、结果、参考实现与基线可执行文件；`main` 分支不再保留 `bench/`。
**后续基准对比校验统一在本分支进行**；OpenHashTab 对比的摘要结论与理论上界见 `main` 分支 `docs/DEVELOPMENT.md` 的「多文件批量与 OpenHashTab 对比（含理论上界）」一节。

## 目录

| 路径 | 说明 |
|---|---|
| `openssl_bench.c` | 配对基准用的 OpenSSL 参考实现（CI `bench-sha256.yml` 原先编译它；`main` 的工作流改为从本分支读取） |
| `oht-cmp/` | 与 OpenHashTab `HashEngineBenchmark`（commit `2a44515`）交替对比的脚本、基线 exe 与 10 份结果 |
| `oht-cmp/bin/HashEngineBenchmark.exe` | 归档的 OpenHashTab 基准程序（commit `2a44515`，LLVM 23.1.3 + NASM 2.16.03 构建，GPL-3.0，许可见 `oht-cmp/COPYING`） |
| `fh-batch-probe/` | 多文件批量 `flow.Run` 探针（workers / 本地时区首次加载 / 每文件 `Format` 耗时） |

## oht-cmp 脚本

测试环境：i5-9300H（4 核 8 线程，无 SHA-NI）、32 GB 内存、Windows、Go 1.27.5；数据均为热缓存，OpenHashTab 与 file-hasher 逐轮交替取中位数。

> 脚本中的 `G:\Agents\file-hasher\bench\oht-cmp`（`$w` / `.cmd` 的 `PATH`）为作者本机路径，换机器需自行调整。对比脚本直接使用归档的 `bin\HashEngineBenchmark.exe`，无需本地构建 OpenHashTab。

| 文件 | 作用 |
|---|---|
| `run-bench.ps1` | 初步对比：单文件 1 GiB 与批量循环（`-Mode all|single|batch`） |
| `interleave.ps1` | 单文件 1 GiB 逐轮交替（SHA-256 / MD5 / SHA-512 / 三算法），7 轮中位数摘要 |
| `multifile.ps1` | 多文件对比（`many` 256×4 MiB、`small` 2048×128 KiB；`-g` / `-c` 交替 7 轮），支持 `-Rounds`、`-LogFile` |
| `tune-j.ps1` | `-j` 文件并发调参（2/4/8/16/32，3 轮中位数） |
| `configure-oht.cmd` / `build-oht.cmd` | 仅重编译 HashEngineBenchmark 时需要：在 `%TEMP%\oht-bench`（OpenHashTab 源码，commit `2a44515`）配置/编译 |
| `download-llvm.ps1` | 仅重编译时需要：下载 LLVM 23.1.3（经本机代理 `127.0.0.1:49000` 分片）到 `toolchain/llvm/` |

运行前准备（均被 `.gitignore` 忽略，不入库）：

- `bin\file-hasher.exe`：`go build -o bench/oht-cmp/bin/file-hasher.exe .`（对比不同优化版本时替换为对应二进制）
- `data\big\Directory 0\File 0.bin`（1 GiB）、`data\many\`（256×4 MiB）、`data\small\`（2048×128 KiB）
- `lists\many-triple.txt`、`lists\small-triple.txt`：`-c` 校验用清单（`file-hasher -g ... -a MD5,SHA256,SHA512 -o ...` 生成）

口径：`file-hasher` 的 `internal` 取自输出里的 `耗时:`（不含进程启动），`wall` 含进程启动/退出；OpenHashTab 取 `HashEngineBenchmark` 自报吞吐。

## oht-cmp 结果

| 文件 | 内容 |
|---|---|
| `results-single.txt` | 单文件 1 GiB：OpenHashTab 原始 7 轮输出 + file-hasher 7 轮（SHA-256 / 三算法） |
| `results-single-sanity.txt` | 单文件 1 GiB 交替 5 轮摘要（SHA-256 / 三算法） |
| `results-interleave.txt` | 单文件 1 GiB 逐算法（SHA-256 / MD5 / SHA-512 / 三算法）交替 7 轮摘要 |
| `results-batch.txt` | 多文件初步对比（many 三算法 / many SHA-256 / small 三算法；OpenHashTab 原始输出 + file-hasher 逐文件外部循环） |
| `results-tune-j.txt` | `-j` 调参：优化前 |
| `results-tune-j-after1.txt` | `-j` 调参：首轮优化（批量共享读缓冲池/小文件内联）后 |
| `results-tune-j-multialg.txt` | `-j` 调参：多算法 `-g` 后 |
| `results-multifile-g3-baseline.txt` | `multifile.ps1` 基线：多算法 `-g` 支持前（三算法以 `g3` 方式执行） |
| `results-multifile-multialg-baseline.txt` | `multifile.ps1` 基线：多算法 `-g` 支持后、批量优化前 |
| `results-multifile.txt` | `multifile.ps1` 最终完整结果（`docs/DEVELOPMENT.md` 对比表的来源） |

## fh-batch-probe

用于排查单进程多文件 `flow.Run` 的耗时构成（workers 并发、每文件 `ModTime().Format` 首次触发 Go 本地时区懒加载等）：

```bash
go run ./bench/fh-batch-probe -mode gen   -dir <data-dir> -count 256 -size 4194304
go run ./bench/fh-batch-probe -mode bench -dir <data-dir> -workers 8 -format
```
