<p align="center">
  <b>English</b> · <a href="README.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/banner.svg" alt="file-hasher — a lightweight, fast, cross-platform file hashing utility" width="880">
</p>

<div align="center">

**A lightweight, fast, cross-platform file hashing utility**

Computes MD5 + SHA256 + SHA512 by default · Matches hashes from your clipboard · One single executable, zero dependencies

[![Release](https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat-square&logo=github&label=Release)](https://github.com/Ausli/file-hasher/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat-square&label=CI)](https://github.com/Ausli/file-hasher/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat-square&logo=go&label=Go)](go.mod)
[![License](https://img.shields.io/github/license/Ausli/file-hasher?style=flat-square&color=blue&label=License)](LICENSE)
[![Platform](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS-0078D6?style=flat-square)](#quick-start)
[![Stars](https://img.shields.io/github/stars/Ausli/file-hasher?style=flat-square&logo=github&label=Stars&color=yellow)](https://github.com/Ausli/file-hasher/stargazers)

[Quick Start](#quick-start) · [Usage](#usage) · [Clipboard Matching](#clipboard-matching) · [GUI](#gui) · [Context Menu](#windows-context-menu) · [Development](#development--implementation)

</div>

## Features

- 🎯 **Three algorithms by default**: MD5, SHA256 and SHA512; `-a` also supports SHA1, SHA224, SHA384 and CRC32 (IEEE, non-cryptographic checksum)
- ⚡ **Read once, hash in parallel**: one sequential read feeds every algorithm at once, overlapping disk I/O with hashing — large files are never re-read
- 📋 **Clipboard matching**: reads text hashes from the clipboard and compares them one by one; matching algorithms get the whole row highlighted and tagged `✅ 与剪贴板一致` (matches clipboard)
  - Understands `sha256:37b7…`, `sha256 = 37b7…`, `SHA-512：37b7…`, `SHA256 (filename) = 37b7…`, `crc32:1a2b3c4d`, bare hex, and `sha256sum` output lines
  - Computes missing algorithms automatically if the clipboard mentions one that wasn't requested (e.g. `sha1:…`)
  - If the clipboard holds an image / file or no hash is recognized, it just prints a one-line notice without affecting normal output
- 🚀 **Automatically picks the fastest hash implementation** (no external OpenSSL DLL; consistent behavior on Windows / Linux / macOS)
  - On common amd64 CPUs, SHA-2 uses AVX2 assembly, about 10–20% faster than the Go standard library; on CPUs with SHA-NI, SHA224 / SHA256 switch to hardware instructions (1.5–2 GB/s)
  - MD5, SHA1 and other platforms use the Go standard library; see [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) for implementation details and benchmarks
- 🖥️ **Windows GUI**: the Windows archive ships `file-hasher-gui.exe` (`windowsgui` subsystem, no console window) — custom-drawn with Win32 GDI, zero third-party dependencies, follows the system light / dark theme; see [GUI](#gui)
- 🖱️ **Windows context menu**: one single entry, choose between `regular` / `all` modes and overwrite the configuration at any time
- 🪟 **Terminal and pipe friendly**: in a terminal it pauses at 「按任意键退出...」 (press any key to exit), on success or error; when output is redirected to a pipe / file it doesn't pause and emits no color control codes
- 📦 **Single file, zero dependencies**: one native executable, no runtime required

## Quick Start

Download the archive for your platform from [Releases](https://github.com/Ausli/file-hasher/releases/latest), unzip, and run it (bundled with `README.md`, `README.en.md` and `LICENSE`):

| Platform | Arch | File |
|:---:|:---:|:---|
| Windows | x64 | `file-hasher-windows-amd64.zip` (CLI `file-hasher.exe` + GUI `file-hasher-gui.exe`) |
| Linux | x64 | `file-hasher-linux-amd64.tar.gz` |
| Linux | arm64 | `file-hasher-linux-arm64.tar.gz` |
| macOS | Intel | `file-hasher-darwin-amd64.tar.gz` |
| macOS | Apple Silicon | `file-hasher-darwin-arm64.tar.gz` |

```bash
# Computes MD5 + SHA256 + SHA512 by default and matches them against the clipboard
file-hasher setup.exe
```

> [!TIP]
> Every release ships with `SHA256SUMS`: copy the matching line to your clipboard, then verify the archive with the tool itself.

```bash
# First copy the matching line from SHA256SUMS to your clipboard
file-hasher file-hasher-windows-amd64.zip
```

### Build from Source

Requires Go 1.27+, no CGO:

```bash
# bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o file-hasher .
```

```powershell
# PowerShell
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w" -o file-hasher.exe .

# Optional: GUI build (windowsgui subsystem; placed next to file-hasher.exe, the context menu picks it up automatically)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w -H=windowsgui" -o file-hasher-gui.exe ./gui
```

## Usage

```text
file-hasher <file> [options]
```

| Option | Description |
|---|---|
| `-FilePath <path>` | File path (positional argument also works, PowerShell style is accepted too) |
| `-a`, `-Algorithms <list>` | Algorithms to compute, comma-separated, e.g. `-a SHA1,SHA256`; default `MD5,SHA256,SHA512` |
| `-nopause` | Don't wait for a key press at the end (scripts / command-line usage) |
| `-noclipboard` | Don't read the clipboard or match anything |
| `-b <MB>` | Read buffer size in MB, default 4 MB |
| `-BufferSize <bytes>` | Read buffer size in bytes |
| `-install-menu [regular\|all]` | (Windows) Install / overwrite the context menu, default `regular` |
| `-uninstall-menu` | (Windows) Remove the context menu |
| `-h`, `-help` | Show help |

### Examples

```bash
file-hasher setup.exe                              # default MD5 + SHA256 + SHA512, matched against the clipboard
file-hasher -FilePath "D:\downloads\setup.exe"     # named-argument style
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512
file-hasher firmware.bin -a CRC32                  # CRC32 (IEEE) only — non-cryptographic checksum
file-hasher setup.exe -a SHA256 -nopause
```

### Example Output

With `sha256:a948904f…` in the clipboard (the CLI itself prints Chinese labels):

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

## Clipboard Matching

On startup the tool reads **text** from the clipboard (images / files and other non-text content show a 「无文本内容」 notice), recognizes hashes in it and compares them item by item. Case, surrounding whitespace and line breaks don't matter:

| Format | Example |
|---|---|
| Algorithm prefix + colon / equals sign | `sha256:37b7e169…`, `SHA256 = 37b7e169…`, `SHA-512：37b7…` |
| Algorithm prefix inside a sentence | `校验值 sha256:37b7e169… 请核对` |
| BSD / OpenSSL style | `SHA256 (setup.exe) = 37b7e169…` |
| CRC32 (algorithm prefix required) | `crc32:1a2b3c4d`, `CRC-32 = 1A2B3C4D`, `CRC32 (firmware.bin) = 1a2b3c4d` (IEEE, 8 hex digits) |
| Bare hexadecimal | `37b7e169…` (inferred from length: 32=MD5, 40=SHA1, 56=SHA224, 64=SHA256, 96=SHA384, 128=SHA512) |
| `sha256sum` output line | `37b7e169…  setup.exe` |

> [!NOTE]
> CRC32 is IEEE 802.3 (the same algorithm as zlib / PKZIP; a non-cryptographic checksum for integrity checks only). Only the prefixed 8-digit form is recognized — bare 8-digit hex is ignored to avoid false positives in ordinary text.

Results:

- **Match**: the result row is highlighted end-to-end + tagged `✅ 与剪贴板一致`, and the clipboard summary shows `✅ SHA256 一致`
- **Mismatch**: `❌ SHA256 不一致（剪贴板: …）`
- **Unsupported algorithm** (`sha3-256:`, `blake3:`, etc.): yellow notice, not an error
- **Auto-compute**: when the clipboard contains an algorithm that wasn't computed by default, it is computed too (e.g. `-a MD5` with `sha1:…` in the clipboard also computes SHA1)

## GUI

Windows-only graphical version (`gui/`, `windowsgui` subsystem, no console window), shipped with the Windows archive as `file-hasher-gui.exe`. It shares the same hashing implementations and argument semantics as the CLI; the window is custom-drawn with Win32 GDI, has no third-party dependencies, and runs from a single file.

<p align="center">
  <img src="docs/gui.png" alt="Windows GUI: hello.txt with MD5 / SHA256 / SHA512, the SHA256 row matching the clipboard is highlighted" width="680">
</p>

- **File info**: file name, full path, size, modification time
- **Parallel computation + progress**: MD5 / SHA256 / SHA512 by default (`-a` selects others); the window opens immediately showing 「计算中…」 and a percentage per algorithm, then refreshes when background hashing finishes
- **Copy**: one row per algorithm with a Copy button on the right; 「复制全部」 at the bottom copies `algorithm: hash` lines; a brief 「已复制 XXX」 toast appears after copying
- **Clipboard matching**: same parsing rules as the CLI (algorithm prefixes, bare hex, `sha256sum` lines, ...); matching rows are highlighted and tagged `✓ 与剪贴板一致`, with a summary at the bottom; algorithms found in the clipboard but not requested are computed automatically
- **Appearance**: follows the system light / dark theme (via `AppsUseLightTheme`), Win11 rounded corners and title bar color (DWM), DPI aware, button hover highlight, <kbd>Esc</kbd> to close; long hashes wrap automatically
- **Error display**: missing files or invalid arguments show an error window in the same style; read failures during hashing are shown on the affected algorithm row as `错误: …`

Options are compatible with the CLI (unrecognized `-` flags are ignored, so the context menu can pass arguments directly):

```powershell
file-hasher-gui.exe C:\downloads\setup.exe                      # default MD5 + SHA256 + SHA512
file-hasher-gui.exe -FilePath "C:\downloads\setup.exe" -a SHA256,SHA512
file-hasher-gui.exe setup.exe -noclipboard                      # ignore the clipboard
```

| Option | Description |
|---|---|
| `-FilePath <path>` | File path (positional argument also works) |
| `-a`, `-Algorithms <list>` | Algorithms to compute; default `MD5,SHA256,SHA512` |
| `-noclipboard` | Don't read the clipboard or match anything |

- When installing the context menu (`-install-menu`), if `file-hasher-gui.exe` sits next to `file-hasher.exe`, the menu entry points to the GUI version; otherwise it falls back to the `conhost.exe` console version (see [Windows context menu](#windows-context-menu))
- Only Windows has a GUI; on other platforms `gui/` is an empty `main` so `go build ./...` still passes; see [Build from Source](#build-from-source) for build commands

## Windows Context Menu

The tool comes with a menu installer (writes to the current user registry `HKCU\Software\Classes\*\shell\FileHasher`, no administrator rights required). There is **one single context-menu entry**, configured in one of two modes:

```bat
:: Regular (default): menu shows "查看文件哈希（常规）" — MD5 + SHA256 + SHA512, matched against the clipboard
file-hasher.exe -install-menu

:: All: menu shows "查看文件哈希（全部）" — MD5 + SHA1 + SHA224 + SHA256 + SHA384 + SHA512 + CRC32
file-hasher.exe -install-menu all

:: Remove the menu entry
file-hasher.exe -uninstall-menu
```

- Re-running `-install-menu` **overwrites** the previous configuration with the new mode (e.g. installing 「常规」 first and then running `-install-menu all` switches to 「全部」)
- If `file-hasher-gui.exe` (the GUI version, see [GUI](#gui); Windows file names are case-insensitive) exists in the same directory, the menu entry points to it (custom-drawn window, copy support, no console); otherwise it uses a `conhost.exe`-hosted console build (avoids the Windows Terminal cold start)
- `-a` on the command line always takes precedence over the menu configuration: `file-hasher.exe file -a SHA256` computes SHA256 only
- The registry command stores the full path of the current exe — re-run `-install-menu` after moving the exe

<details>
<summary>Prefer not to use the installer? Add the registry keys manually (click to expand)</summary>

<br>

```bat
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "MUIVerb" /d "查看文件哈希（常规）" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "Icon" /d "imageres.dll,-102" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher\command" /ve /d "\"C:\Tools\file-hasher.exe\" -FilePath \"%1\"" /f
```

Explorer replaces `%1` with the full path of the right-clicked file.

</details>

## Development & Implementation

Want benchmarks, internals, project layout, or instructions for running tests / contributing? See [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md) (in Chinese):

- Performance: measured comparisons between the AVX2 assembly (translated from OpenSSL 4.1.1), the Go standard library, and OpenSSL, plus implementation notes
- Project layout and dependency direction
- How it works: the read-and-hash pipeline and clipboard parsing
- Environment variables (`HASH_DEBUG=1`)
- Development and test commands, CI behavior, and release flow

## License

[MIT](LICENSE) © richsnow

Third-party code: `internal/hashing/sha256_openssl_avx2_amd64.s` and `internal/hashing/sha512_openssl_avx2_amd64.s` are translated from OpenSSL 4.1.1 (Apache-2.0; upstream tag/commit, generation commands, original assembly SHA-256 and change notes are in [NOTICE](NOTICE)); full license text in [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt).

---

<div align="center">

If this little tool helps you, a ⭐ Star would be appreciated.

</div>
