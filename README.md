<p align="center">
  <b>简体中文</b> · <a href="README.en.md">English</a>
</p>

<p align="center">
  <img src="docs/banner.svg" alt="file-hasher — 轻量、快速、跨平台的文件哈希校验工具" width="880">
</p>

<div align="center">

**轻量、快速、跨平台的文件哈希校验工具**

默认计算 MD5 + SHA256 + SHA512 · 自动识别并比对剪贴板里的哈希 · 单个可执行文件，零依赖

[![Release](https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat-square&logo=github&label=Release)](https://github.com/Ausli/file-hasher/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat-square&label=CI)](https://github.com/Ausli/file-hasher/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat-square&logo=go&label=Go)](go.mod)
[![License](https://img.shields.io/github/license/Ausli/file-hasher?style=flat-square&color=blue&label=License)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-0078D6?style=flat-square)](#快速开始)
[![Stars](https://img.shields.io/github/stars/Ausli/file-hasher?style=flat-square&logo=github&label=Stars&color=yellow)](https://github.com/Ausli/file-hasher/stargazers)

[快速开始](#快速开始) · [用法](#用法) · [剪贴板比对](#剪贴板比对) · [图形界面](#图形界面gui) · [右键菜单](#windows-右键菜单) · [开发与实现](#开发与实现)

</div>

## 特性

- 🎯 **默认三算法**：MD5、SHA256、SHA512；`-a` 可选 SHA1、SHA224、SHA384、CRC32（IEEE，非加密校验）
- ⚡ **单次读盘、多算法并行**：一次顺序读盘同时喂给所有算法，读盘与计算重叠，大文件不反复读盘
- 📋 **剪贴板自动比对**：读取剪贴板里的文本哈希并逐项比对，一致的算法整行高亮并标注 `✅ 与剪贴板一致`
  - 支持 `sha256:37b7…`、`sha256 = 37b7…`、`SHA-512：37b7…`、`SHA256 (文件名) = 37b7…`、`crc32:1a2b3c4d`、裸十六进制、`sha256sum` 输出行
  - 剪贴板里出现了未计算的算法（如 `sha1:…`）时自动补算
  - 剪贴板是图片 / 文件或没有识别到哈希时只提示一句，不影响正常输出
- 🚀 **自动选择最快的哈希实现**（不依赖外部 OpenSSL DLL，Windows / Linux / macOS 行为一致）
  - 常见 amd64 CPU 上 SHA-2 走 AVX2 汇编，比 Go 标准库快约 10–20%；带 SHA-NI 的 CPU 上 SHA224 / SHA256 自动改用硬件指令（1.5–2 GB/s）
  - MD5、SHA1 及其余平台走 Go 标准库；实现细节与实测数据见 [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md)
- 🖥️ **Windows 图形界面版**：Windows 压缩包附带 `file-hasher-gui.exe`（`windowsgui` 子系统，无控制台窗口），Win32 GDI 自绘、零第三方依赖，跟随系统深 / 浅色主题；详见[图形界面（GUI）](#图形界面gui)
- 🖱️ **Windows 右键菜单**：一个入口，`常规` / `全部` 两种模式二选一，可随时覆盖配置
- 🪟 **对双击 / 管道友好**：终端窗口里默认停在「按任意键退出...」，成功和报错都会停住；输出被重定向到管道 / 文件时不暂停、不输出颜色控制字符
- 📦 **单文件、零依赖**：一个原生可执行文件，无需运行时

## 快速开始

到 [Releases](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台的压缩包，解压即用（压缩包内附 `README.md`、`README.en.md` 与 `LICENSE`）：

| 平台 | 架构 | 文件名 |
|:---:|:---:|:---|
| Windows | x64 | `file-hasher-windows-amd64.zip`（含命令行版 `file-hasher.exe` + 图形版 `file-hasher-gui.exe`） |
| Linux | x64 | `file-hasher-linux-amd64.tar.gz` |
| Linux | arm64 | `file-hasher-linux-arm64.tar.gz` |
| macOS | Intel | `file-hasher-darwin-amd64.tar.gz` |
| macOS | Apple Silicon | `file-hasher-darwin-arm64.tar.gz` |

```bash
# 默认计算 MD5 + SHA256 + SHA512，并与剪贴板里的哈希比对
file-hasher setup.exe
```

> [!TIP]
> 每个 Release 都附带 `SHA256SUMS`：把对应那一行复制到剪贴板，再用本工具校验压缩包本身。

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

# 可选：图形窗口版（windowsgui 子系统；放到 file-hasher.exe 同目录后，右键菜单自动改用它）
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w -H=windowsgui" -o file-hasher-gui.exe ./gui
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
file-hasher firmware.bin -a CRC32                  # 只算 CRC32（IEEE，非加密校验）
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
| CRC32（必须带算法前缀） | `crc32:1a2b3c4d`、`CRC-32 = 1A2B3C4D`、`CRC32 (firmware.bin) = 1a2b3c4d`（IEEE，8 位十六进制） |
| 裸十六进制 | `37b7e169…`（按长度判断：32=MD5、40=SHA1、56=SHA224、64=SHA256、96=SHA384、128=SHA512） |
| `sha256sum` 输出行 | `37b7e169…  setup.exe` |

> [!NOTE]
> CRC32 使用 IEEE 802.3（与 zlib / PKZIP 相同的算法，非加密校验，仅用于完整性检查）；只识别带算法前缀的 8 位十六进制，裸 8 位十六进制不会被识别，以免在普通文本里误报。

比对结果：

- **一致**：结果行整行高亮 + `✅ 与剪贴板一致`，并在「剪贴板对比」里给出 `✅ SHA256 一致`
- **不一致**：`❌ SHA256 不一致（剪贴板: …）`
- **暂不支持的算法**（`sha3-256:`、`blake3:` 等）：黄色提示，不报错
- **自动补算**：剪贴板里出现默认没算的算法时会自动一起算（例如只指定了 `-a MD5`，剪贴板是 `sha1:…`，会把 SHA1 一起算）

## 图形界面（GUI）

Windows 专属的图形窗口版（`gui/`，`windowsgui` 子系统，不弹控制台窗口），随 Windows 压缩包一起发布（`file-hasher-gui.exe`）。与命令行版共用同一套哈希实现与参数语义；窗口用 Win32 GDI 自绘，无第三方依赖，单文件运行。

<p align="center">
  <img src="docs/gui.png" alt="Windows 图形界面版截图：显示 hello.txt 的 MD5 / SHA256 / SHA512，其中与剪贴板一致的 SHA256 行高亮" width="680">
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
|---|---|
| `-FilePath <路径>` | 文件路径（位置参数亦可） |
| `-a`、`-Algorithms <列表>` | 要计算的算法；默认 `MD5,SHA256,SHA512` |
| `-noclipboard` | 不读取剪贴板、不进行比对 |

- 安装右键菜单（`-install-menu`）时，若 `file-hasher-gui.exe` 与 `file-hasher.exe` 同目录，菜单项自动指向图形版；否则回退 `conhost.exe` 控制台版（见[Windows 右键菜单](#windows-右键菜单)）
- 仅 Windows 提供图形版；非 Windows 平台 `gui/` 是空 `main`，`go build ./...` 正常通过；源码构建命令见[从源码编译](#从源码编译)

## Windows 右键菜单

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

## 开发与实现

想了解性能数据、内部原理、项目结构，或者要跑测试 / 参与开发？见 [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md)：

- 性能：AVX2 汇编（翻译自 OpenSSL 4.1.1）与 Go 标准库、OpenSSL 的实测对比及实现说明
- 项目结构与依赖方向
- 工作原理：读盘与计算的流水线、剪贴板解析
- 环境变量（`HASH_DEBUG=1`）
- 开发与测试命令、CI 行为与发布流程

## 许可证

[MIT](LICENSE) © richsnow

第三方代码：`internal/hashing/sha256_openssl_avx2_amd64.s`、`internal/hashing/sha512_openssl_avx2_amd64.s` 翻译自 OpenSSL 4.1.1（Apache-2.0；上游 tag/commit、生成命令、原始汇编 SHA-256 与修改说明见 [NOTICE](NOTICE)），许可证全文见 [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt)。

---

<div align="center">

如果这个小工具帮到了你，欢迎点个 ⭐ Star 支持一下。

</div>
