<div align="center">

# file-hasher

**轻量、快速、跨平台的文件哈希校验工具**

默认计算 MD5 + SHA256 + SHA512，自动与剪贴板里的哈希文本比对并高亮一致项

[![Release](https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat-square&logo=github)](https://github.com/Ausli/file-hasher/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat-square&label=CI)](https://github.com/Ausli/file-hasher/actions/workflows/ci.yml)
[![License](https://img.shields.io/github/license/Ausli/file-hasher?style=flat-square&color=blue)](LICENSE)
[![Go](https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat-square&logo=go&label=Go)](go.mod)
![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-0078D6?style=flat-square)

</div>

## 目录

[特性](#特性) · [安装](#安装) · [用法](#用法) · [剪贴板比对](#剪贴板比对) · [Windows 右键菜单](#windows-右键菜单) · [性能](#性能) · [工作原理](#工作原理) · [环境变量](#环境变量) · [开发与测试](#开发与测试) · [许可证](#许可证)

## 特性

- 🎯 **默认三算法**：MD5、SHA256、SHA512；可选 SHA1、SHA224、SHA384（`-a` 指定）
- ⚡ **多算法并行 + 单次读盘**：单读线程按 4 MB 分块读文件并广播给所有算法线程，读盘与计算重叠；读缓冲循环复用（固定 4 块，引用计数归还），不再每块新分配 4 MB
- 📋 **剪贴板自动比对**：读取剪贴板里的文本哈希，一致的算法整行高亮并标注 `✅ 与剪贴板一致`
  - 支持 `sha256:37b7…`、`sha256 = 37b7…`、`SHA-512：37b7…`、`SHA256 (文件名) = 37b7…`、裸十六进制、`sha256sum` 输出行
  - 剪贴板里出现了某个算法（如 `sha1:…`）而本次没算它时，会自动补算
  - 剪贴板是图片 / 文件、没有识别到哈希时只提示一句，不影响正常输出
- 🚀 **自动选择最快的哈希实现**
  - **Windows**：优先动态加载 OpenSSL 的汇编实现（`libcrypto-4-x64.dll` / `libcrypto-3-x64.dll`）；SHA224/SHA256 在无 SHA-NI 但有 AVX2+BMI2 的 CPU 上用 AVX2 汇编（`sha256_openssl_avx2_amd64.s`，翻译自 OpenSSL `sha256_block_data_order_avx2`，Apache-2.0，见 `NOTICE`），SHA384/SHA512 在有 AVX2+BMI2 的 CPU 上用 AVX2 汇编（`sha512_openssl_avx2_amd64.s`，翻译自 OpenSSL `sha512_block_data_order_avx2`），其余算法继续用 OpenSSL；找不到 OpenSSL 时全部走 Go 标准库 + 这些 AVX2 汇编
  - **Linux / macOS**：Go 标准库（内含 SHA-NI / ARMv8 SHA 等汇编实现，运行时自动选择）+ AVX2 SHA-2 汇编（无 SHA-NI 的 amd64 上 SHA224/SHA256 比标准库快约 10–15%，SHA384/SHA512 在 AVX2 amd64 上比标准库快约 15–20%）
- 🖱️ **Windows 右键菜单**：一个入口，`常规` / `全部` 两种模式二选一，可随时覆盖配置
- 🪟 **对右键 / 双击友好**：在终端窗口里默认停在「按任意键退出...」，成功和报错都会停住；输出被重定向到管道 / 文件时不暂停、不输出颜色控制字符
- 📦 **单文件、零依赖**：一个原生可执行文件，无需运行时

## 安装

### 下载预编译版本

到 [Releases](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台的压缩包，解压即用（压缩包内附 `README.md` 与 `LICENSE`）：

| 平台 | 架构 | 文件名 |
|---|---|---|
| Windows | x64 | `file-hasher-windows-amd64.zip` |
| Linux | x64 | `file-hasher-linux-amd64.tar.gz` |
| Linux | arm64 | `file-hasher-linux-arm64.tar.gz` |
| macOS | Intel | `file-hasher-darwin-amd64.tar.gz` |
| macOS | Apple Silicon | `file-hasher-darwin-arm64.tar.gz` |

每个 Release 都附带 `SHA256SUMS`，可用本工具自己校验压缩包：

```bash
# 先把 SHA256SUMS 里对应的那一行复制到剪贴板
file-hasher file-hasher-windows-amd64.zip
```

### 从源码编译

需要 Go 1.27+，无需 CGO：

```bash
# bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o file-hasher .
```

```powershell
# PowerShell
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w" -o file-hasher.exe .
```

## 用法

```text
file-hasher <文件路径> [选项]
```

| 选项 | 说明 |
|---|---|
| `-FilePath <路径>` | 文件路径（位置参数亦可，兼容 PowerShell 写法） |
| `-a`、`-Algorithms <列表>` | 要计算的算法，逗号分隔，如 `-a SHA1,SHA256`；默认 `MD5,SHA256,SHA512` |
| `-nopause` | 结束时不等待按键（脚本 / 命令行调用） |
| `-noclipboard` | 不读取剪贴板、不进行对比 |
| `-b <MB>` | 读缓冲大小，默认 4 MB |
| `-BufferSize <字节>` | 读缓冲大小，按字节计 |
| `-install-menu [regular\|all]` | （Windows）安装 / 覆盖右键菜单，默认 `regular` |
| `-uninstall-menu` | （Windows）移除右键菜单 |
| `-h`、`-help` | 显示帮助 |

### 示例

```bash
file-hasher setup.exe                              # 默认 MD5 + SHA256 + SHA512，并对比剪贴板
file-hasher -FilePath "D:\downloads\setup.exe"     # 命名参数写法
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512
file-hasher setup.exe -a SHA256 -nopause
```

### 输出示例

剪贴板中是 `sha256:a948904f…` 时：

```text
📁 文件信息
════════════════════════════
名称:   hello.txt
路径:   C:\tmp\hello.txt
大小:   12 B
修改:   2026-12-27 00:33:07

🔍 开始计算哈希值（MD5、SHA256、SHA512）...

🔒 哈希值结果
MD5     : 6F5902AC237024BDD0C176CB93063DC4
SHA256  : A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447  ✅ 与剪贴板一致
SHA512  : DB3974A97F2407B7CAE1AE637C003068...

📋 剪贴板对比
   ✅ SHA256 一致

✅ 计算完成 [耗时: 0.05s]
```

## 剪贴板比对

启动时自动读取剪贴板里的**文本**（图片 / 文件等非文本会提示「无文本内容」），识别其中的哈希值并逐项比对。大小写、前后空格、换行都无所谓：

| 格式 | 示例 |
|---|---|
| 算法前缀 + 冒号 / 等号 | `sha256:37b7e169…`、`SHA256 = 37b7e169…`、`SHA-512：37b7…` |
| 夹在句子里的算法前缀 | `校验值 sha256:37b7e169… 请核对` |
| BSD / OpenSSL 风格 | `SHA256 (setup.exe) = 37b7e169…` |
| 裸十六进制 | `37b7e169…`（按长度判断：32=MD5、40=SHA1、56=SHA224、64=SHA256、96=SHA384、128=SHA512） |
| `sha256sum` 输出行 | `37b7e169…  setup.exe` |

比对结果：

- **一致**：结果行整行高亮 + `✅ 与剪贴板一致`，并在「剪贴板对比」里给出 `✅ SHA256 一致`
- **不一致**：`❌ SHA256 不一致（剪贴板: …）`
- **暂不支持的算法**（`sha3-256:`、`blake3:` 等）：黄色提示，不报错
- **自动补算**：剪贴板里出现默认没算的算法时会自动一起算（例如只指定了 `-a MD5`，剪贴板是 `sha1:…`，会把 SHA1 一起算）

## Windows 右键菜单

工具自带菜单安装命令（写入当前用户注册表 `HKCU\Software\Classes\*\shell\FileHasher`，无需管理员权限）。右键菜单**只有一个入口**，行为二选一：

```bat
:: 常规（默认）：菜单显示「查看文件哈希（常规）」，计算 MD5 + SHA256 + SHA512 并对比剪贴板
file-hasher.exe -install-menu

:: 全部：菜单显示「查看文件哈希（全部）」，计算 MD5 + SHA1 + SHA224 + SHA256 + SHA384 + SHA512
file-hasher.exe -install-menu all

:: 移除菜单项
file-hasher.exe -uninstall-menu
```

- 重复执行 `-install-menu` 会用新模式**覆盖**之前的配置（例如先装了「常规」，再执行 `-install-menu all` 就切换为「全部」）
- 命令行里的 `-a` 始终优先于菜单配置：`file-hasher.exe 文件 -a SHA256` 只算 SHA256
- 注册表命令里记录的是当前 exe 的完整路径，移动 exe 后重新执行一次 `-install-menu` 即可

<details>
<summary>不想用安装命令？手动写入注册表（点击展开）</summary>

```bat
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "MUIVerb" /d "查看文件哈希（常规）" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "Icon" /d "imageres.dll,-102" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher\command" /ve /d "\"C:\Tools\file-hasher.exe\" -FilePath \"%1\"" /f
```

资源管理器会把 `%1` 替换成被右键文件的完整路径。

</details>

## 性能

256 MB 文件，默认三算法（MD5 + SHA256 + SHA512），i5-9300H（4 核，无 SHA-NI），单核吞吐（32 MiB 内存数据，受频率/温度影响；SHA384/SHA512 为多轮 ABCCBA 配对中位数，其余为单次最好值）：

| 算法 | 自研 AVX2 | Go 标准库 | OpenSSL 4.1.1（AVX2） |
|---|---|---|---|
| SHA224 | ~460 MB/s | ~390 MB/s | ~450 MB/s |
| SHA256 | ~440 MB/s | ~405 MB/s | ~447 MB/s |
| SHA384 | ~650 MB/s | ~553 MB/s | ~653 MB/s |
| SHA512 | ~641 MB/s | ~539 MB/s | ~650 MB/s |

说明：

- MD5 / SHA-1 / SHA-2 的单条消息是 Merkle–Damgård 串行链，**单个文件的同一个算法无法拆到多核**；能并行的只有不同算法，所以总耗时 ≈ 最慢那个算法（通常是无 SHA-NI 时的 SHA-256 或 SHA-512）的单核速度
- SHA-256 压缩函数（`sha256_openssl_avx2_amd64.s`）逐指令翻译自 OpenSSL 的 `sha256_block_data_order_avx2`（`crypto/sha/asm/sha512-x86_64.pl` 生成，Apache-2.0，归属见 `NOTICE`）：BMI2 `RORX` 循环移位、BMI1 `ANDN` 算 Ch、`LEA` 三操作数加法、Σ0(a) 跨轮流水；消息调度一次处理两个连续块（YMM 高低 128 位各一块），与第一块轮函数交错发射；热循环 16 轮为一轮，适配 uop cache
- SHA-512 压缩函数（`sha512_openssl_avx2_amd64.s`）逐指令翻译自 OpenSSL 的 `sha512_block_data_order_avx2`（同一个生成脚本）：80 轮 64 位轮函数 + AVX2 消息调度（YMM 同时算相邻两个 128 字节块），同样用 BMI2 `RORXQ` / BMI1 `ANDNQ` / `LEA`；固定 Go 栈帧配合动态 64 字节对齐的虚拟窗口指针，循环结构保持 OpenSSL 原样；SHA384 复用同一压缩函数（不同 IV、截断输出）。SHA384/SHA512 实测性能基本一致，均比标准库 AVX2 快约 18–19%，与 OpenSSL AVX2 相差约 1.5%（主要是代码对齐/Go 调用开销；实验过 `PCALIGN`，在 Intel 本机反而略慢且历史数据显示 AMD 上方向相反，故不采用）。CI 配对实测 SHA256 与 OpenSSL 持平（Intel Xeon 上 ±0.5%）
- 在带 SHA-NI 的 CPU（Intel Ice Lake 及以后大核 / AMD Zen 及以后 / Apple Silicon）上，SHA224/SHA256 自动改用硬件指令（标准库或 OpenSSL 自带），可达 1.5–2 GB/s；SHA384/SHA512 继续走 AVX2 汇编（Go 标准库的 SHA512 也只有 AVX2 路径）；在支持 Intel SHA512 扩展（`vsha512rnds2/msg1/msg2`）的 CPU 上，Windows 自动模式会让 SHA384/SHA512 走 OpenSSL 的硬件汇编路径（Linux/macOS 标准库暂未提供该路径，仍用 AVX2）
- 256 MB 文件默认三算法端到端约 0.69–0.80 s（受 CPU 频率/温度影响较大），OpenSSL、混合引擎、纯 Go+AVX2 三条路径实测差距在 ±3% 以内
- 想再快只能换可并行的算法（如 BLAKE3，但摘要与标准 SHA-2 不兼容），或批量多文件时按文件并行

## 工作原理

1. `computeHashes` 启动一个读线程 + 每个算法一个工作线程；读线程每读满一块（默认 4 MB）就把同一份数据发给所有工作线程，再读下一块（通道容量 2，内存有界），读盘与计算重叠；读缓冲循环复用（固定 4 块，引用计数归零后还给缓冲池）
2. 每个工作线程用各自的哈希实例（OpenSSL EVP、AVX2 SHA-2 或 Go 标准库）增量更新，结束后输出大写十六进制
3. 剪贴板文本用 O(n) 手写扫描（不用正则，避免超长/病态文本下的性能塌方）识别出 `(算法, 哈希)` 候选，与计算结果按算法比对（不区分大小写）；一致的算法在输出时整行高亮

## 环境变量

| 变量 | 作用 |
|---|---|
| `HASH_DEBUG=1` | 在 stderr 打印实际使用的引擎（OpenSSL 版本与 DLL 路径，或 Go 标准库） |
| `HASH_OPENSSL_DLL=<路径>` | （Windows）强制使用指定的 libcrypto DLL |
| `HASH_ENGINE=go` / `openssl` | （Windows）强制指定哈希引擎：`go` = 标准库 + AVX2 SHA-2，`openssl` = 全部用 OpenSSL |

## 开发与测试

```bash
go vet ./...
go test ./... -v

# 重新生成基准变体汇编（仅 benchsha256 标签编译，用于 CI 同机配对对比）
go run sha256_avx2_gen.go

# 本地跑配对基准（自研变体 / OpenSSL 翻译版 / 标准库；设置 BENCH_OPENSSL_BIN 可加 OpenSSL 子进程）
go test -tags benchsha256 -run TestBenchSHA256 -v .
```

<details>
<summary><code>.github/workflows/ci.yml</code> 的行为（点击展开）</summary>

- **推 `main` / PR**：在 Ubuntu、Windows、macOS 上运行 `go vet`、单元测试和冒烟测试（核对 `hello world\n` 的 MD5/SHA256/SHA512、`-FilePath` 写法、文件不存在时返回非 0），并交叉编译 5 个平台产物
- **只改文档不跑 CI**：仅当 `*.go`、`go.mod`、`go.sum` 或工作流文件变化时才触发；README、LICENSE 等改动不会触发（`v*` 标签推送不受此限制，始终走发布流程）
- **缓存**：通过 `actions/setup-go` 缓存 Go 模块与构建缓存（以 `go.mod` 为缓存键）
- **推送 `v*` 标签**：
  - Windows 测试一通过，先发布 **pre-release**（仅含 Windows 版本），即使 macOS 排队 / 失败也能先拿到可用版本
  - 三平台测试与 5 个平台构建全部通过后，自动打包（Windows `.zip`，Linux / macOS `.tar.gz`，均附 README / LICENSE）、生成 `SHA256SUMS`，并用完整正式版**覆盖**之前的 pre-release

</details>

## 许可证

[MIT](LICENSE) © richsnow

第三方代码：`sha256_openssl_avx2_amd64.s`、`sha512_openssl_avx2_amd64.s` 翻译自 OpenSSL（Apache-2.0），归属与修改说明见 [NOTICE](NOTICE)，许可证全文见 [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt)。

---

<div align="center">

如果这个小工具帮到了你，欢迎点个 ⭐ Star 支持一下。

</div>
