<p align="right">
  <b>简体中文</b> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <img src="docs/banner.svg" alt="file-hasher" width="840" />
</p>

<p align="center">
  <strong>单文件 · 零依赖 · 剪贴板自动比对的文件哈希校验工具</strong>
</p>

<p align="center">
  <code>MD5</code> · <code>SHA-1</code> · <code>SHA-224</code> · <code>SHA-256</code> · <code>SHA-384</code> · <code>SHA-512</code> · <code>CRC32</code>
</p>

<p align="center">
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><img src="https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat-square&color=18181b&labelColor=27272a&label=release" alt="Release" /></a>
  <a href="https://github.com/Ausli/file-hasher/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat-square&labelColor=27272a&label=ci" alt="CI" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat-square&color=00add8&labelColor=27272a&label=go" alt="Go" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Ausli/file-hasher?style=flat-square&color=52525b&labelColor=27272a&label=license" alt="License" /></a>
  <img src="https://img.shields.io/badge/cgo-disabled-52525b?style=flat-square&labelColor=27272a" alt="CGO Disabled" />
  <img src="https://img.shields.io/badge/platform-win%20%7C%20linux%20%7C%20macos-3f3f46?style=flat-square&labelColor=27272a" alt="Platform" />
</p>

<p align="center">
  <a href="#安装">安装</a> ·
  <a href="#用法">用法</a> ·
  <a href="#剪贴板自动比对">剪贴板比对</a> ·
  <a href="#windows-gui--右键菜单">Windows 集成</a> ·
  <a href="#性能与实现">性能与实现</a> ·
  <a href="#从源码编译">编译</a>
</p>

---

下载完文件、顺手复制网页上的校验值，直接跑一下就完事——不用拼命令、不用肉眼逐位对齐。

```text
$ file-hasher hello.txt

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

> 剪贴板内容：`sha256:a948904f…`（大小写、空白、换行与常见格式均自动容错）。

---

## 核心特性

| 维度 | 说明 |
| :--- | :--- |
| **单次读盘** | 顺序读取一次（默认 4 MB buffer），读盘与多算法计算并行重叠 |
| **硬件加速** | amd64 且 CPU 支持 AVX2+BMI1+BMI2 时，SHA-224/256/384/512 走翻译自 OpenSSL 的 AVX2 汇编（比 Go 标准库快约 10–20%）；CPU 带 SHA-NI 时 SHA-224/256 让位给 Go 标准库的硬件指令（1.5–2 GB/s）；不依赖 OpenSSL DLL |
| **剪贴板比对** | 自动识别常见哈希格式并高亮匹配项；出现默认未算的算法（如 `sha1:`）时自动补算 |
| **交互与脚本双友好** | 终端里默认停住防闪退（成功与报错均保留）；重定向至管道 / 文件时自动去色且不暂停 |
| **原生轻量** | `CGO_ENABLED=0` 单文件零运行时依赖；Windows 包附带 Win32 GDI 自绘 GUI（无控制台黑框，跟随系统深浅色） |
| **克制集成** | Windows 右键菜单仅占一个入口，`regular` / `all` 两种模式按需切换 |

---

## 安装

### 预编译二进制

前往 [Releases](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台压缩包，解压即用（内含 `README.md`、`README.en.md` 与 `LICENSE`）：

| 平台 | 架构 | 文件 |
| :--- | :--- | :--- |
| Windows | `amd64` | `file-hasher-windows-amd64.zip` *(含 CLI `file-hasher.exe` + `file-hasher-gui.exe`)* |
| Linux | `amd64` | `file-hasher-linux-amd64.tar.gz` |
| Linux | `arm64` | `file-hasher-linux-arm64.tar.gz` |
| macOS | `amd64` | `file-hasher-darwin-amd64.tar.gz` |
| macOS | `arm64` | `file-hasher-darwin-arm64.tar.gz` |

**自校验**：每个 Release 均附带 `SHA256SUMS`。复制其中对应压缩包的那一行到剪贴板，然后运行：

```sh
file-hasher file-hasher-windows-amd64.zip
```

---

## 用法

```text
file-hasher <文件路径> [选项]
```

默认计算 `MD5`、`SHA256`、`SHA512` 并自动对比剪贴板；通过 `-a` 可按需指定 `SHA1`、`SHA224`、`SHA384`、`CRC32`（IEEE，非加密校验）。

### 参数

| 参数 | 说明 | 默认值 |
| :--- | :--- | :--- |
| `-FilePath <路径>` | 文件路径（也可直接传位置参数，兼容 PowerShell 风格） | — |
| `-a`, `-Algorithms <列表>` | 逗号分隔的算法列表，如 `SHA1,SHA256` | `MD5,SHA256,SHA512` |
| `-b <MB>` | 读盘缓冲区大小（MB，1~256） | `4` |
| `-BufferSize <字节>` | 读盘缓冲区大小（字节，4 KB~64 MB） | — |
| `-noclipboard` | 跳过剪贴板读取与比对 | `false` |
| `-nopause` | 结束时不等待按键（脚本 / CI 调用） | `false` |
| `-install-menu [regular\|all]` | *Windows* — 安装或覆盖右键菜单 | `regular` |
| `-uninstall-menu` | *Windows* — 移除右键菜单 | — |
| `-h`, `-help` | 显示帮助 | — |

### 常用示例

```sh
# 默认算法 + 剪贴板自动比对
file-hasher setup.exe

# 命名参数写法（兼容 PowerShell 习惯）
file-hasher -FilePath "D:\downloads\setup.exe"

# 指定多算法
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512

# 仅计算 CRC32（IEEE，非加密校验）
file-hasher firmware.bin -a CRC32

# 脚本场景：仅算 SHA256，不等待按键
file-hasher setup.exe -a SHA256 -nopause
```

---

## 剪贴板自动比对

直接复制网页、Release 页面或终端里的校验文本即可，无需手动清洗前缀或换行：

| 常见格式 | 示例 |
| :--- | :--- |
| 冒号 / 等号键值 | `sha256:37b7…` · `sha256 = 37b7…` · `SHA-512：37b7…` |
| OpenSSL / BSD 风格 | `SHA256 (filename) = 37b7…` |
| CRC32 | `crc32:1a2b3c4d` |
| `sha256sum` 输出行 | `<hex>  filename` |
| 裸十六进制 | `a948904f…` |

- 剪贴板中出现当前未计算的算法（如 `sha1:…`）时，会自动补算并参与比对。
- 剪贴板为图片、文件或未识别到有效哈希时，仅作简短提示，不影响正常输出。

<details>
<summary>边界与细则（点击展开）</summary>

<br>

- **大小写、空白、换行**：不敏感；算法前缀夹在句子中间同样识别（如 `校验值 sha256:37b7… 请核对`）。
- **裸十六进制**：按长度推断算法（32=MD5、40=SHA1、56=SHA224、64=SHA256、96=SHA384、128=SHA512），且需位于行首（允许前置 `#`）。
- **CRC32**：IEEE 802.3（与 zlib / PKZIP 相同，非加密校验）。只识别带算法前缀且恰好 8 位十六进制的写法（`crc32:1a2b3c4d`、`CRC-32 = 1A2B3C4D`、`CRC32 (firmware.bin) = 1a2b3c4d`）；**裸 8 位十六进制不识别**，以免在普通文本里误报。
- **比对结果**：一致 → 整行高亮 + `✅ 与剪贴板一致`，摘要区显示 `✅ SHA256 一致`；不一致 → `❌ SHA256 不一致（剪贴板: …）`。
- **暂不支持的算法**（`sha3-256:`、`blake3:` 等）：黄色提示，不报错。

</details>

---

## Windows GUI & 右键菜单

### 图形界面（GUI）

Windows 专属的图形窗口版（`gui/`，`windowsgui` 子系统，不弹控制台窗口），随 Windows 压缩包一起发布（`file-hasher-gui.exe`）。与命令行版共用同一套哈希实现与参数语义；窗口用 Win32 GDI 自绘，无第三方依赖，单文件运行。

<p align="center">
  <img src="docs/gui.png" alt="Windows 图形界面版截图：显示 hello.txt 的 MD5 / SHA256 / SHA512，其中与剪贴板一致的 SHA256 行高亮" width="720">
</p>

- **文件信息**：文件名、完整路径、大小、修改时间
- **并行计算 + 进度**：默认 MD5 / SHA256 / SHA512（`-a` 可指定其它算法）；窗口立即弹出并显示各算法的「计算中…」与百分比进度，后台计算完成后自动刷新
- **复制**：每个算法一行，右侧「复制」按钮复制该哈希；底部「复制全部」按 `算法: 哈希` 每行复制；复制成功后底部短暂提示「已复制 XXX」
- **剪贴板比对**：解析规则与命令行版一致（算法前缀、裸十六进制、`sha256sum` 输出行等）；一致的行整行高亮并标注 `✓ 与剪贴板一致`，底部说明比对结果；剪贴板里出现未指定的算法时自动补算
- **窗口外观**：跟随系统深 / 浅色主题（读 `AppsUseLightTheme`）、Win11 圆角窗口与标题栏配色（DWM）、DPI 感知、按钮悬停高亮、<kbd>Esc</kbd> 关闭；哈希过长自动折行
- **错误提示**：缺少文件或参数错误时用同风格窗口显示错误信息；计算中读取失败会在对应算法行标注 `错误: …`

参数与命令行版兼容（未列出的 `-` 选项会被忽略，右键菜单可直接传参）：

```powershell
file-hasher-gui.exe C:\downloads\setup.exe                      # 默认 MD5 + SHA256 + SHA512
file-hasher-gui.exe -FilePath "C:\downloads\setup.exe" -a SHA256,SHA512
file-hasher-gui.exe setup.exe -noclipboard                      # 不读剪贴板、不比对
```

| 选项 | 说明 |
| :--- | :--- |
| `-FilePath <路径>` | 文件路径（位置参数亦可） |
| `-a`, `-Algorithms <列表>` | 要计算的算法；默认 `MD5,SHA256,SHA512` |
| `-noclipboard` | 不读取剪贴板、不进行比对 |

- 仅 Windows 提供图形版；非 Windows 平台 `gui/` 是空 `main`，`go build ./...` 正常通过；源码构建命令见[从源码编译](#从源码编译)

### Windows 右键菜单

工具自带菜单安装命令（写入当前用户注册表 `HKCU\Software\Classes\*\shell\FileHasher`，无需管理员权限）。右键菜单**只有一个入口**，行为二选一：

```bat
:: 常规（默认）：菜单显示「查看文件哈希（常规）」，计算 MD5 + SHA256 + SHA512 并对比剪贴板
file-hasher.exe -install-menu

:: 全部：菜单显示「查看文件哈希（全部）」，计算 MD5 + SHA1 + SHA224 + SHA256 + SHA384 + SHA512 + CRC32
file-hasher.exe -install-menu all

:: 移除菜单项
file-hasher.exe -uninstall-menu
```

- 重复执行 `-install-menu` 会用新模式**覆盖**之前的配置（例如先装了「常规」，再执行 `-install-menu all` 就切换为「全部」）
- 同目录下存在 `file-hasher-gui.exe`（图形窗口版，见[图形界面（GUI）](#图形界面gui)；Windows 文件名大小写不敏感）时，菜单项指向它（自绘窗口、可复制、不经控制台）；否则用 `conhost.exe` 托管控制台版（绕过 Windows Terminal 冷启动）
- 命令行里的 `-a` 始终优先于菜单配置：`file-hasher.exe 文件 -a SHA256` 只算 SHA256
- 注册表命令里记录的是当前 exe 的完整路径，移动 exe 后重新执行一次 `-install-menu` 即可

<details>
<summary>不想用安装命令？手动写入注册表（点击展开）</summary>

<br>

```bat
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "MUIVerb" /d "查看文件哈希（常规）" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "Icon" /d "imageres.dll,-102" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher\command" /ve /d "\"C:\Tools\file-hasher.exe\" -FilePath \"%1\"" /f
```

资源管理器会把 `%1` 替换成被右键文件的完整路径。

</details>

---

## 性能与实现

- **调度策略**：amd64 且 CPU 支持 AVX2+BMI1+BMI2（操作系统保存了 YMM 状态）时，SHA-224/256/384/512 走翻译自 OpenSSL 4.1.1 的 AVX2 汇编，比 Go 标准库快约 10–20%；若 CPU 带 SHA-NI，SHA-224/256 让位给 Go 标准库的 SHA-NI 汇编（1.5–2 GB/s）。其余情况——MD5、SHA-1、CRC32，以及非 amd64、不支持 AVX2 的 CPU 或 `-tags purego` 构建——一律走 Go 标准库。
- **跨平台一致性**：零外部 C 库 / OpenSSL DLL 依赖，Windows、Linux、macOS 行为一致。
- **基准与文档**：架构细节、实现取舍及实测数据见 [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md)；基准入口为 `go test -tags benchsha256 -run TestBenchSHA256 -v ./internal/hashing`（变体汇编由 `go run ./tools/genbench` 生成，`bench/openssl_bench.c` 是配对基准用的 OpenSSL 参考实现）。

<details>
<summary>想看当前 CPU 实际启用了哪套引擎？设置 HASH_DEBUG=1（点击展开）</summary>

<br>

设置环境变量 `HASH_DEBUG=1` 后，程序会在 stderr 打印本次实际启用的引擎，例如：

```text
[engine] Go 标准库 + AVX2 SHA224/SHA256/SHA384/SHA512 汇编
```

CPU 不支持 AVX2 或使用 `-tags purego` 构建时打印 `[engine] Go 标准库`。

</details>

---

## 从源码编译

需要 **Go 1.27+**，全程无需 CGO：

```sh
# Linux / macOS
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o file-hasher .
```

```powershell
# Windows (CLI)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w" -o file-hasher.exe .

# Windows (GUI, windowsgui 子系统)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w -H=windowsgui" -o file-hasher-gui.exe ./gui
```

---

## 许可证

主项目采用 [MIT](LICENSE) 许可证（© richsnow）。

第三方代码：`internal/hashing/sha256_openssl_avx2_amd64.s`、`internal/hashing/sha512_openssl_avx2_amd64.s` 翻译自 OpenSSL 4.1.1（Apache-2.0；上游 tag/commit、生成命令、原始汇编 SHA-256 与修改说明见 [NOTICE](NOTICE)），许可证全文见 [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt)。

---

<div align="center">

如果这个小工具帮到了你，欢迎点个 ⭐ Star 支持一下。

</div>
