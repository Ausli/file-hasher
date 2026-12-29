<p align="right">
  <b>English</b> · <a href="README.md">简体中文</a>
</p>

<p align="center">
  <img src="docs/banner.svg" alt="file-hasher" width="840" />
</p>

<p align="center">
  <strong>Single file · zero dependencies · file hashing with clipboard matching</strong>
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
  <a href="#installation">Installation</a> ·
  <a href="#usage">Usage</a> ·
  <a href="#clipboard-matching">Clipboard matching</a> ·
  <a href="#windows-gui--context-menu">Windows integration</a> ·
  <a href="#performance--implementation">Performance &amp; implementation</a> ·
  <a href="#build-from-source">Build</a>
</p>

---

Download a file, copy the checksum from the page, run the tool — no command assembling, no eyeballing hex digits.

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

> Clipboard content: `sha256:a948904f…` (the CLI itself prints Chinese labels; case, whitespace, line breaks and common formats are handled automatically).

---

## Features

| Aspect | Details |
| :--- | :--- |
| **Single read** | One sequential pass (4 MB buffer by default); disk reads overlap with hashing of every algorithm |
| **Hardware acceleration** | On amd64 CPUs with AVX2+BMI1+BMI2, SHA-224/256/384/512 use AVX2 assembly translated from OpenSSL (~10–20% faster than the Go standard library); when the CPU has SHA-NI, SHA-224/256 defer to the Go standard library's hardware instructions (1.5–2 GB/s); no external OpenSSL DLL |
| **Clipboard matching** | Recognizes common hash formats and highlights matches; computes algorithms that weren't requested (e.g. `sha1:`) on the fly |
| **Terminal and pipe friendly** | In a terminal it pauses at the end so the window doesn't flash away (kept on success and error); when output is redirected to a pipe / file it drops colors and doesn't pause |
| **Native and small** | One `CGO_ENABLED=0` executable, zero runtime dependencies; the Windows archive bundles a Win32 GDI custom-drawn GUI (no console window, follows the system light / dark theme) |
| **Restrained integration** | A single Windows context-menu entry, switchable between `regular` / `all` modes |

---

## Installation

### Prebuilt binaries

Download the archive for your platform from [Releases](https://github.com/Ausli/file-hasher/releases/latest), unzip, and run (bundled with `README.md`, `README.en.md` and `LICENSE`):

| Platform | Arch | File |
| :--- | :--- | :--- |
| Windows | `amd64` | `file-hasher-windows-amd64.zip` *(CLI `file-hasher.exe` + GUI `file-hasher-gui.exe`)* |
| Linux | `amd64` | `file-hasher-linux-amd64.tar.gz` |
| Linux | `arm64` | `file-hasher-linux-arm64.tar.gz` |
| macOS | `amd64` | `file-hasher-darwin-amd64.tar.gz` |
| macOS | `arm64` | `file-hasher-darwin-arm64.tar.gz` |

**Self-check**: every release ships with `SHA256SUMS`. Copy the line for the archive you downloaded to the clipboard, then run:

```sh
file-hasher file-hasher-windows-amd64.zip
```

---

## Usage

```text
file-hasher <file> [options]
```

Computes `MD5`, `SHA256` and `SHA512` by default and matches them against the clipboard; use `-a` to pick `SHA1`, `SHA224`, `SHA384`, `CRC32` (IEEE, non-cryptographic checksum) instead.

### Options

| Option | Description | Default |
| :--- | :--- | :--- |
| `-FilePath <path>` | File path (positional argument also works, PowerShell style is accepted too) | — |
| `-a`, `-Algorithms <list>` | Comma-separated algorithm list, e.g. `SHA1,SHA256` | `MD5,SHA256,SHA512` |
| `-b <MB>` | Read buffer size in MB (1–256) | `4` |
| `-BufferSize <bytes>` | Read buffer size in bytes (4 KB–64 MB) | — |
| `-noclipboard` | Skip reading the clipboard and matching | `false` |
| `-nopause` | Don't wait for a key press at the end (scripts / CI) | `false` |
| `-install-menu [regular\|all]` | *Windows* — install or overwrite the context menu | `regular` |
| `-uninstall-menu` | *Windows* — remove the context menu | — |
| `-h`, `-help` | Show help | — |

### Examples

```sh
# Default algorithms + clipboard matching
file-hasher setup.exe

# Named-argument style (PowerShell habit)
file-hasher -FilePath "D:\downloads\setup.exe"

# Multiple algorithms
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512

# CRC32 only (IEEE, non-cryptographic checksum)
file-hasher firmware.bin -a CRC32

# Script scenario: SHA256 only, no key press at the end
file-hasher setup.exe -a SHA256 -nopause
```

---

## Clipboard matching

Copy the checksum text from a web page, a release page or a terminal — no need to strip prefixes or line breaks by hand:

| Common format | Example |
| :--- | :--- |
| Colon / equals key-value | `sha256:37b7…` · `sha256 = 37b7…` · `SHA-512：37b7…` |
| OpenSSL / BSD style | `SHA256 (filename) = 37b7…` |
| CRC32 | `crc32:1a2b3c4d` |
| `sha256sum` output line | `<hex>  filename` |
| Bare hex | `a948904f…` |

- If the clipboard mentions an algorithm that wasn't computed (e.g. `sha1:…`), it is computed and matched automatically.
- If the clipboard holds an image, a file or no recognizable hash, it just prints a short notice without affecting the normal output.

<details>
<summary>Edge cases and details (click to expand)</summary>

<br>

- **Case, whitespace, line breaks**: ignored; an algorithm prefix embedded in a sentence is recognized too (e.g. `校验值 sha256:37b7… 请核对`).
- **Bare hex**: algorithm inferred from length (32=MD5, 40=SHA1, 56=SHA224, 64=SHA256, 96=SHA384, 128=SHA512), and it must start the line (a leading `#` is allowed).
- **CRC32**: IEEE 802.3 (the same algorithm as zlib / PKZIP; non-cryptographic). Only the prefixed, exactly 8-hex-digit form is recognized (`crc32:1a2b3c4d`, `CRC-32 = 1A2B3C4D`, `CRC32 (firmware.bin) = 1a2b3c4d`); **bare 8-digit hex is not recognized**, to avoid false positives in ordinary text.
- **Results**: match → the row is highlighted + `✅ 与剪贴板一致`, and the summary shows `✅ SHA256 一致`; mismatch → `❌ SHA256 不一致（剪贴板: …）`.
- **Unsupported algorithms** (`sha3-256:`, `blake3:`, etc.): yellow notice, not an error.

</details>

---

## Windows GUI & context menu

### GUI

Windows-only graphical version (`gui/`, `windowsgui` subsystem, no console window), shipped with the Windows archive as `file-hasher-gui.exe`. It shares the same hashing implementations and argument semantics as the CLI; the window is custom-drawn with Win32 GDI, has no third-party dependencies, and runs from a single file.

<p align="center">
  <img src="docs/gui.png" alt="Windows GUI: hello.txt with MD5 / SHA256 / SHA512, the SHA256 row matching the clipboard is highlighted" width="720">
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
| :--- | :--- |
| `-FilePath <path>` | File path (positional argument also works) |
| `-a`, `-Algorithms <list>` | Algorithms to compute; default `MD5,SHA256,SHA512` |
| `-noclipboard` | Don't read the clipboard or match anything |

- Only Windows has a GUI; on other platforms `gui/` is an empty `main` so `go build ./...` still passes; see [Build from source](#build-from-source) for build commands

### Windows context menu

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

---

## Performance & implementation

- **Dispatch strategy**: on amd64 CPUs with AVX2+BMI1+BMI2 (and OS support for YMM state), SHA-224/256/384/512 use the AVX2 assembly translated from OpenSSL 4.1.1, ~10–20% faster than the Go standard library; when the CPU has SHA-NI, SHA-224/256 defer to the Go standard library's SHA-NI assembly (1.5–2 GB/s). Everything else — MD5, SHA-1, CRC32, and non-amd64, CPUs without AVX2 or `-tags purego` builds — uses the Go standard library.
- **Cross-platform consistency**: no external C libraries / OpenSSL DLLs; Windows, Linux and macOS behave the same.
- **Benchmarks and docs**: architecture notes, trade-offs and measured data live in [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) (in Chinese); the benchmark entry point is `go test -tags benchsha256 -run TestBenchSHA256 -v ./internal/hashing` (variant assembly is generated by `go run ./tools/genbench`, and `bench/openssl_bench.c` is the OpenSSL reference implementation used for paired benchmarks).

<details>
<summary>Want to see which engine your CPU actually enables? Set HASH_DEBUG=1 (click to expand)</summary>

<br>

With the environment variable `HASH_DEBUG=1` set, the program prints the enabled engine to stderr, for example:

```text
[engine] Go 标准库 + AVX2 SHA224/SHA256/SHA384/SHA512 汇编
```

On CPUs without AVX2 or in `-tags purego` builds it prints `[engine] Go 标准库`.

</details>

---

## Build from source

Requires **Go 1.27+**, no CGO needed:

```sh
# Linux / macOS
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o file-hasher .
```

```powershell
# Windows (CLI)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w" -o file-hasher.exe .

# Windows (GUI, windowsgui subsystem)
$env:CGO_ENABLED = "0"; go build -trimpath -ldflags "-s -w -H=windowsgui" -o file-hasher-gui.exe ./gui
```

---

## License

Main project: [MIT](LICENSE) (© richsnow).

Third-party code: `internal/hashing/sha256_openssl_avx2_amd64.s` and `internal/hashing/sha512_openssl_avx2_amd64.s` are translated from OpenSSL 4.1.1 (Apache-2.0; upstream tag/commit, generation commands, original assembly SHA-256 and change notes are in [NOTICE](NOTICE)); full license text in [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt).

---

<div align="center">

If this little tool helps you, a ⭐ Star would be appreciated.

</div>
