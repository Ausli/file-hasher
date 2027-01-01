<p align="right">
  <b>简体中文</b> · <a href="USAGE.en.md">English</a>
</p>

# 完整使用说明

返回 [README](../README.md) · 开发与实现细节见 [DEVELOPMENT.md](DEVELOPMENT.md)

## 目录

[快速开始](#快速开始) · [终端输出示例](#终端输出示例) · [参数](#参数) · [多文件校验清单（CLI）](#多文件校验清单cli) · [剪贴板自动比对](#剪贴板自动比对) · [Windows 图形界面（GUI）](#windows-图形界面gui) · [Windows 右键菜单](#windows-右键菜单) · [环境变量](#环境变量) · [预编译版本（Release）](#预编译版本release) · [从源码编译](#从源码编译) · [许可证](#许可证)

## 快速开始

```text
file-hasher <文件路径> [选项]
```

单文件模式默认计算 `MD5`、`SHA256`、`SHA512` 并自动对比剪贴板；通过 `-a` 可按需指定 `SHA1`、`SHA224`、`SHA384`、`SHA3-224`、`SHA3-256`、`SHA3-384`、`SHA3-512`、`BLAKE3`、`CRC32`（IEEE，非加密校验）。

命令行还提供多文件校验清单模式（仅 CLI，GUI 仍处理单文件）：`file-hasher -g <文件或目录>... [-o 清单]` 生成校验文件，`file-hasher -c <校验文件>` 按清单逐文件校验。

## 终端输出示例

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

✅ 计算完成 [耗时: 0.050s]
```

> 剪贴板内容：`sha256:a948904f…`（大小写、空白、换行与常见格式均自动容错）。

## 参数

| 参数 | 说明 | 默认值 |
| :--- | :--- | :--- |
| `-FilePath <路径>` | 文件路径（也可直接传位置参数，兼容 PowerShell 风格） | — |
| `-a`, `-Algorithms <列表>` | 逗号分隔的算法列表，如 `SHA1,SHA256`；`-g` 生成模式可指定多个算法（每个文件一次读取并行算完）；`-c` 校验模式可选，用于无算法前缀的清单行 | 单文件 `MD5,SHA256,SHA512`；生成 `SHA256` |
| `-b <MB>` | 读盘缓冲区大小（MB，1~256） | `4` |
| `-BufferSize <字节>` | 读盘缓冲区大小（字节，4 KB~64 MB） | — |
| `-g`, `-generate` | 生成校验文件模式：接受多个文件/目录（目录递归，不跟随符号链接） | `false` |
| `-c`, `-check <校验文件>` | 校验模式：按清单逐文件比对，全部通过退出码 0，否则 1 | — |
| `-o`, `-output <路径>` | 生成模式输出路径；不指定时把清单写标准输出 | 标准输出 |
| `-j`, `-jobs <N>` | 多文件并发数（1~256） | `min(CPU核数, 8)` |
| `-noclipboard` | 跳过剪贴板读取与比对（单文件模式） | `false` |
| `-nopause` | 结束时不等待按键（脚本 / CI 调用） | `false` |
| `-install-menu [regular\|all]` | *Windows* — 安装或覆盖右键菜单 | `regular` |
| `-uninstall-menu` | *Windows* — 移除右键菜单 | — |
| `-h`, `-help` | 显示帮助 | — |

- 在终端里运行时，结束（包括报错）后默认停住等待按键，防止窗口一闪而过；`-nopause` 可关闭。
- 输出重定向到管道 / 文件时自动去色且不暂停。

### 常用示例

```sh
# 默认算法 + 剪贴板自动比对
file-hasher setup.exe

# 命名参数写法（兼容 PowerShell 习惯）
file-hasher -FilePath "D:\downloads\setup.exe"

# 指定多算法（含 SHA-3 / BLAKE3）
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512,SHA3-256,SHA3-512,BLAKE3

# 仅计算 CRC32（IEEE，非加密校验）
file-hasher firmware.bin -a CRC32

# 脚本场景：仅算 SHA256，不等待按键
file-hasher setup.exe -a SHA256 -nopause
```

## 多文件校验清单（CLI）

图形界面仍只处理单个文件；多文件生成/校验只在命令行提供，复用同一套算法与计算管线。

### 生成校验文件（`-g`）

```sh
# 多文件或目录（目录递归）生成 SHA256 校验清单
file-hasher -g a.zip b.zip dist/ -o SHA256SUMS

# 不指定 -o：只向标准输出写清单行（无标题/颜色/耗时，不暂停，便于重定向或管道）
file-hasher -g a.zip b.zip

# 非 SHA-2 算法（SHA3-256、BLAKE3 等）写成带算法标签的格式
file-hasher -g dist/ -a BLAKE3 -o B3SUMS

# 多算法一次读取：每个文件按 -a 顺序输出各算法一行
file-hasher -g dist/ -a MD5,SHA256,SHA512 -o CHECKSUMS
```

- 默认算法 `SHA256`；`-a` 可指定多个算法（如 `MD5,SHA256,SHA512`），同一文件只读盘一次、并行计算全部算法，清单行按文件顺序、同一文件内按 `-a` 顺序排列。
- 清单格式：`MD5`、`SHA1`、`SHA-224/256/384/512` 与 `CRC32` 写 `sha256sum` 兼容的 GNU 行（`<小写十六进制>  <路径>`），单算法 `SHA256SUMS` 可直接交给外部 `sha256sum -c` 复核；`SHA3-*`、`BLAKE3` 等与 SHA-2 同长度、按长度无法区分的算法写标签行（`ALGO (<路径>) = <十六进制>`）。包含多种算法的清单请用本工具 `-c` 校验（外部 `sha256sum` 只识别自己对应的算法与长度）。
- 清单中的相对路径以输出文件所在目录为基准（写标准输出时为当前目录）；跨盘等无法相对时写绝对路径；分隔符统一为 `/`。
- `-o` 写 UTF-8 + LF（建议 Windows 用 `-o`，PowerShell 的 `>` 默认写 UTF-16LE；本工具校验模式能识别 UTF-16 BOM，但其他工具未必）。
- 目录递归不跟随符号链接；`-o` 指向的文件即使位于被遍历目录中也会被自动排除。
- 任一文件读取/格式化失败时不会写出或覆盖目标文件，错误输出到 stderr，退出码 1。
- 多文件按文件级并发计算（默认 `min(CPU核数, 8)`，`-j` 可调）；小文件（≤256 KiB 且不超过一个分块）在文件 worker 内同步读入并依次计算全部算法，其余文件内部仍是单读线程 + 每算法工作线程；批量任务共享按大小分档复用的读缓冲池。
- `-g` 在终端里输出标准输出时不暂停；写 `-o` 文件时仍按常规在终端暂停（脚本请加 `-nopause`）。

### 校验模式（`-c`）

```sh
file-hasher -c SHA256SUMS
file-hasher -c dist/SHA256SUMS -j 8 -nopause
# 无算法前缀的裸清单（如外部工具生成的 BLAKE3）
file-hasher -c B3PLAIN -a BLAKE3
```

- 清单中的相对路径相对于**校验文件所在目录**解析，与当前工作目录无关；绝对路径直接使用。
- 支持的清单内容：
  - GNU 风格：`<hex>  <路径>`（文本模式）、`<hex> *<路径>`（二进制标记）及 GNU 反斜杠转义；无算法前缀时按摘要长度推断（`MD5`、`SHA1`、`SHA224/256/384/512`、`CRC32`；同长度优先 SHA-2，如 64 位推断为 `SHA256`）。
  - BSD / OpenSSL 标签风格：`ALGO (<路径>) = <hex>`，如 `SHA256 (a.bin) = ...`、`SHA3-256 (a.bin) = ...`、`BLAKE3 (a.bin) = ...`、`CRC32 (a.bin) = ...`。
  - 空行与 `#` 注释忽略；文件编码支持 UTF-8（可带 BOM）与 UTF-16 LE/BE（带 BOM）。
- `-a <算法>` 可选：指定没有算法前缀的清单行使用的算法（例如外部生成的 BLAKE3 裸清单）；长度不匹配会记为无效行。
- 同一个文件出现多条校验项（如同时有 MD5 和 SHA256）时合并算法、只读盘一次。
- 逐条输出 `✅` / `❌ 不一致` / `⚠️ 缺失或读取失败`，最后汇总 `通过 / 不一致 / 缺失 / 读取失败 / 无效行`；至少一条有效项且无任何失败/无效行时退出码 0，否则 1。
- 校验模式不展示修改时间，不触发单文件模式里的本地时区初始化开销；批处理延迟主要是读盘与哈希本身。

## 剪贴板自动比对

直接复制网页、Release 页面或终端里的校验文本即可，无需手动清洗前缀或换行：

| 常见格式 | 示例 |
| :--- | :--- |
| 冒号 / 等号键值 | `sha256:37b7…` · `sha256 = 37b7…` · `SHA-512：37b7…` |
| OpenSSL / BSD 风格 | `SHA256 (filename) = 37b7…` |
| SHA-3 | `sha3-256:37b7…` · `SHA3-256 (filename) = 37b7…` |
| BLAKE3 | `blake3:37b7…` · `BLAKE3 (filename) = 37b7…` |
| CRC32 | `crc32:1a2b3c4d` |
| `sha256sum` 输出行 | `<hex>  filename` |
| 裸十六进制 | `a948904f…` |

- 剪贴板中出现当前未计算的算法（如 `sha1:…`）时，会自动补算并参与比对。
- **裸十六进制按长度依次匹配**：同一长度对应多个算法时（如 64 位 = SHA256 / SHA3-256 / BLAKE3），先比对已算结果，未命中则从最常见算法开始逐轮补算下一个候选（SHA-2 → SHA-3 → BLAKE3），命中即停；计算时显示进度条与「第 r/t 轮」提示。
- 剪贴板为图片、文件或未识别到有效哈希时，仅作简短提示，不影响正常输出。

<details>
<summary>边界与细则（点击展开）</summary>

<br>

- **大小写、空白、换行**：不敏感；算法前缀夹在句子中间同样识别（如 `校验值 sha256:37b7… 请核对`）。
- **裸十六进制**：按长度推断算法（32=MD5、40=SHA1、56=SHA224 / SHA3-224、64=SHA256 / SHA3-256 / BLAKE3、96=SHA384 / SHA3-384、128=SHA512 / SHA3-512），且需位于行首（允许前置 `#`）。同长度有多个算法时从最常见开始依次匹配：已算结果先比对，未命中再逐轮补算下一个候选，命中即停（例如默认算法下裸 64 位先比 SHA256，不匹配才补算 SHA3-256，再不匹配才补算 BLAKE3）；也可直接带算法前缀（如 `sha3-256:…`、`blake3:…`）或由 `-a` 指定。
- **CRC32**：IEEE 802.3（与 zlib / PKZIP 相同，非加密校验）。只识别带算法前缀且恰好 8 位十六进制的写法（`crc32:1a2b3c4d`、`CRC-32 = 1A2B3C4D`、`CRC32 (firmware.bin) = 1a2b3c4d`）；**裸 8 位十六进制不识别**，以免在普通文本里误报。
- **比对结果**：一致 → 整行高亮 + `✅ 与剪贴板一致`，摘要区显示 `✅ SHA256 一致`；不一致 → `❌ SHA256 不一致（剪贴板: …）`；裸哈希走完同长度全部候选仍不一致时显示 `❌ 裸哈希与同长度候选均不一致（已依次尝试: …）`。
- **暂不支持的算法**（如 `blake2b:`）：黄色提示，不报错。

</details>

## Windows 图形界面（GUI）

Windows 专属的图形窗口版（`gui/`，`windowsgui` 子系统，不弹控制台窗口），随 Windows 压缩包一起发布（`file-hasher-gui.exe`）。与命令行版共用同一套哈希实现与参数语义；窗口用 Win32 GDI 自绘，无第三方依赖，单文件运行。

- **文件信息**：文件名、完整路径、大小、修改时间
- **并行计算 + 进度条**：默认 MD5 / SHA256 / SHA512（`-a` 可指定其它算法）；窗口立即弹出并显示各算法的「计算中…」，底部显示当前阶段与图形进度条（如「正在计算 … 45%」「裸哈希依次匹配（第 1/2 轮）：SHA3-256 … 45%」），后台计算完成后自动刷新
- **复制**：每个算法一行，右侧「复制」按钮复制该哈希；底部「复制全部」按 `算法: 哈希` 每行复制；复制成功后底部短暂提示「已复制 XXX」
- **剪贴板比对**：解析规则与命令行版一致（算法前缀、裸十六进制、`sha256sum` 输出行等）；裸十六进制同样按常见度依次匹配（命中即停），计算时显示阶段与进度条；一致的行整行高亮并标注 `✓ 与剪贴板一致`，底部说明比对结果；剪贴板里出现未指定的带前缀算法时自动补算
- **窗口外观**：跟随系统深 / 浅色主题（读 `AppsUseLightTheme`）、Win11 圆角窗口与标题栏配色（DWM）、DPI 感知、按钮悬停高亮、<kbd>Esc</kbd> 关闭；哈希过长自动折行；算法较多或屏幕较小时窗口高度不超过屏幕工作区，自动启用垂直滚动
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

## Windows 右键菜单

工具自带菜单安装命令（写入当前用户注册表 `HKCU\Software\Classes\*\shell\FileHasher`，无需管理员权限）。右键菜单**只有一个入口**，行为二选一：

```bat
:: 常规（默认）：菜单显示「查看文件哈希（常规）」，计算 MD5 + SHA256 + SHA512 并对比剪贴板
file-hasher.exe -install-menu

:: 全部：菜单显示「查看文件哈希（全部）」，计算全部算法（含 SHA-3、BLAKE3）
file-hasher.exe -install-menu all

:: 移除菜单项
file-hasher.exe -uninstall-menu
```

- 重复执行 `-install-menu` 会用新模式**覆盖**之前的配置（例如先装了「常规」，再执行 `-install-menu all` 就切换为「全部」）
- 同目录下存在 `file-hasher-gui.exe`（图形窗口版，见[图形界面（GUI）](#windows-图形界面gui)；Windows 文件名大小写不敏感）时，菜单项指向它（自绘窗口、可复制、不经控制台）；否则用 `conhost.exe` 托管控制台版（绕过 Windows Terminal 冷启动）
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

## 环境变量

<details>
<summary>想看当前 CPU 实际启用了哪套引擎？设置 HASH_DEBUG=1（点击展开）</summary>

<br>

设置环境变量 `HASH_DEBUG=1` 后，程序会在 stderr 打印本次实际启用的引擎，例如：

```text
[engine] Go 标准库 + AVX2 SHA224/SHA256/SHA384/SHA512 汇编
```

CPU 不支持 AVX2 或使用 `-tags purego` 构建时打印 `[engine] Go 标准库`。

</details>

## 预编译版本（Release）

前往 [Releases](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台压缩包，解压即用（内含 `README.md`、`README.en.md`、`LICENSE`、`NOTICE` 与 `APACHE-LICENSE-2.0.txt`）：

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

纯 Go 构建（不编译任何汇编，BLAKE3 也走通用纯 Go 实现）：

```sh
CGO_ENABLED=0 go build -tags purego -trimpath -ldflags "-s -w" -o file-hasher .
```

## 许可证

主项目采用 [MIT](../LICENSE) 许可证（© richsnow）。

第三方代码：`internal/hashing/sha256_openssl_avx2_amd64.s`、`internal/hashing/sha512_openssl_avx2_amd64.s` 翻译自 OpenSSL 4.1.1（Apache-2.0；上游 tag/commit、生成命令、原始汇编 SHA-256 与修改说明见 [NOTICE](../NOTICE)），许可证全文见 [APACHE-LICENSE-2.0.txt](../APACHE-LICENSE-2.0.txt)。BLAKE3 正常构建使用 `lukechampine.com/blake3` v1.5.3（MIT，间接依赖 `github.com/klauspost/cpuid/v2`，MIT），`-tags purego` 使用其纯 Go 子集副本 `internal/blake3`（MIT，见 `internal/blake3/UPSTREAM.md`），版权与许可证全文见 [NOTICE](../NOTICE)。

---

<div align="center">

如果这个小工具帮到了你，欢迎点个 ⭐ Star 支持一下。

</div>
