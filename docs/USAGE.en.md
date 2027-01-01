<p align="right">
  <b>English</b> · <a href="USAGE.md">简体中文</a>
</p>

# Full Usage Guide

Back to [README](../README.en.md) · See [DEVELOPMENT.md](DEVELOPMENT.md) for implementation details (in Chinese)

## Contents

[Quick start](#quick-start) · [Terminal output example](#terminal-output-example) · [Options](#options) · [Checksum lists (CLI)](#checksum-lists-cli) · [Clipboard matching](#clipboard-matching) · [Windows GUI](#windows-gui) · [Windows context menu](#windows-context-menu) · [Environment variables](#environment-variables) · [Prebuilt releases](#prebuilt-releases) · [Build from source](#build-from-source) · [License](#license)

## Quick start

```text
file-hasher <file> [options]
```

Single-file mode computes `MD5`, `SHA256` and `SHA512` by default and matches them against the clipboard; use `-a` to pick `SHA1`, `SHA224`, `SHA384`, `SHA3-224`, `SHA3-256`, `SHA3-384`, `SHA3-512`, `BLAKE3`, `CRC32` (IEEE, non-cryptographic checksum) instead.

The CLI also has checksum-list modes (CLI only; the GUI stays single-file): `file-hasher -g <file-or-dir>... [-o list]` generates a checksum file, and `file-hasher -c <checksum-file>` verifies each listed file.

## Terminal output example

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

> Clipboard content: `sha256:a948904f…` (the CLI itself prints Chinese labels; case, whitespace, line breaks and common formats are handled automatically).

## Options

| Option | Description | Default |
| :--- | :--- | :--- |
| `-FilePath <path>` | File path (positional argument also works, PowerShell style is accepted too) | — |
| `-a`, `-Algorithms <list>` | Comma-separated algorithm list, e.g. `SHA1,SHA256`; `-g` may list several algorithms (each file is read once and all algorithms run in parallel); `-c` optionally sets the algorithm for untagged lines | single-file `MD5,SHA256,SHA512`; generate `SHA256` |
| `-b <MB>` | Read buffer size in MB (1–256) | `4` |
| `-BufferSize <bytes>` | Read buffer size in bytes (4 KB–64 MB) | — |
| `-g`, `-generate` | Generate checksum list mode: accepts multiple files/directories (directories are traversed recursively; symlinks are not followed) | `false` |
| `-c`, `-check <checksum-file>` | Verify mode: check every listed file; exit 0 when all pass, 1 otherwise | — |
| `-o`, `-output <path>` | Output path for generate mode; without it the list goes to stdout | stdout |
| `-j`, `-jobs <N>` | Concurrent files for batch modes (1–256) | `min(CPU cores, 8)` |
| `-noclipboard` | Skip reading the clipboard and matching (single-file mode) | `false` |
| `-nopause` | Don't wait for a key press at the end (scripts / CI) | `false` |
| `-install-menu [regular\|all]` | *Windows* — install or overwrite the context menu | `regular` |
| `-uninstall-menu` | *Windows* — remove the context menu | — |
| `-h`, `-help` | Show help | — |

- When run in a terminal, the program pauses at the end (on success and on error) so the window doesn't flash away; `-nopause` disables that.
- When output is redirected to a pipe / file, colors are dropped and it doesn't pause.

### Examples

```sh
# Default algorithms + clipboard matching
file-hasher setup.exe

# Named-argument style (PowerShell habit)
file-hasher -FilePath "D:\downloads\setup.exe"

# Multiple algorithms (including SHA-3 / BLAKE3)
file-hasher setup.exe -a MD5,SHA1,SHA224,SHA256,SHA384,SHA512,SHA3-256,SHA3-512,BLAKE3

# CRC32 only (IEEE, non-cryptographic checksum)
file-hasher firmware.bin -a CRC32

# Script scenario: SHA256 only, no key press at the end
file-hasher setup.exe -a SHA256 -nopause
```

## Checksum lists (CLI)

The GUI still handles a single file only; multi-file generation and verification are CLI features that reuse the same algorithms and hashing pipeline.

### Generate a checksum file (`-g`)

```sh
# Files or directories (recursive) → SHA256 checksum list
file-hasher -g a.zip b.zip dist/ -o SHA256SUMS

# Without -o: pure list lines on stdout (no banner/colors/elapsed, no pause; pipe-friendly)
file-hasher -g a.zip b.zip

# Non-SHA-2 algorithms (SHA3-256, BLAKE3, ...) use tagged lines
file-hasher -g dist/ -a BLAKE3 -o B3SUMS

# Multiple algorithms in one read: one line per algorithm per file, in -a order
file-hasher -g dist/ -a MD5,SHA256,SHA512 -o CHECKSUMS
```

- Default algorithm is `SHA256`; `-a` accepts multiple algorithms (e.g. `MD5,SHA256,SHA512`). Each file is read once and all requested algorithms are computed in parallel; lines are ordered by file, and within a file by `-a` order.
- Format: `MD5`, `SHA1`, `SHA-224/256/384/512` and `CRC32` use GNU `sha256sum`-compatible lines (`<lowercase hex>  <path>`), so a single-algorithm `SHA256SUMS` can be checked by external `sha256sum -c`; `SHA3-*` and `BLAKE3` (same hex length as SHA-2, not distinguishable by length) use tagged lines (`ALGO (<path>) = <hex>`). Lists containing several algorithms should be verified with `file-hasher -c` (external `sha256sum` only accepts the algorithm and length it implements).
- Relative paths in the list are relative to the directory of the output file (or the current directory for stdout); absolute paths are used when a relative path is impossible (e.g. different drives); separators are normalized to `/`.
- `-o` writes UTF-8 + LF (on Windows prefer `-o`: PowerShell's `>` writes UTF-16LE by default; our verifier reads UTF-16 BOM files, but other tools may not).
- Directory traversal does not follow symlinks; the `-o` output file is excluded even when it sits inside a traversed directory.
- If any file fails to read or format, no output file is written or overwritten; errors go to stderr and the exit code is 1.
- Multiple files are hashed concurrently (default `min(CPU cores, 8)`, adjustable with `-j`); small files (≤256 KiB and fitting in one chunk) are read and hashed inline on the file worker, larger files keep one reader + one worker per algorithm, and batch tasks share size-classed reusable read buffers.
- `-g` to stdout does not pause in a terminal; writing `-o` keeps the usual terminal pause unless `-nopause` is given.

### Verify against a checksum file (`-c`)

```sh
file-hasher -c SHA256SUMS
file-hasher -c dist/SHA256SUMS -j 8 -nopause
# Untagged list (e.g. a plain BLAKE3 list from another tool)
file-hasher -c B3PLAIN -a BLAKE3
```

- Relative paths in the checksum file are resolved **relative to the checksum file's directory**, independent of the current working directory; absolute paths are used as-is.
- Supported content:
  - GNU style: `<hex>  <path>` (text mode), `<hex> *<path>` (binary marker), and GNU backslash escapes; untagged hashes are inferred from hex length (`MD5`, `SHA1`, `SHA224/256/384/512`, `CRC32`; when several algorithms share a length, SHA-2 wins, e.g. 64 hex → `SHA256`).
  - BSD / OpenSSL tagged style: `ALGO (<path>) = <hex>`, e.g. `SHA256 (a.bin) = ...`, `SHA3-256 (a.bin) = ...`, `BLAKE3 (a.bin) = ...`, `CRC32 (a.bin) = ...`.
  - Blank lines and `#` comments are ignored; UTF-8 (optional BOM) and UTF-16 LE/BE (with BOM) are accepted.
- Optional `-a <algorithm>` sets the algorithm for untagged lines (e.g. a plain BLAKE3 list from another tool); a length mismatch is reported as an invalid line.
- If the same file has several entries (e.g. MD5 and SHA256), the algorithms are grouped and the file is read once.
- Per-entry output uses `✅` / `❌ mismatch` / `⚠️ missing or read error`, followed by a summary `passed / mismatch / missing / read error / invalid lines`; exit code is 0 only when there is at least one valid entry and no failures/invalid lines, otherwise 1.
- Verify mode doesn't display modification times, so it avoids the per-process local-timezone initialization overhead of single-file mode; batch latency is dominated by reading and hashing.

## Clipboard matching

Copy the checksum text from a web page, a release page or a terminal — no need to strip prefixes or line breaks by hand:

| Common format | Example |
| :--- | :--- |
| Colon / equals key-value | `sha256:37b7…` · `sha256 = 37b7…` · `SHA-512：37b7…` |
| OpenSSL / BSD style | `SHA256 (filename) = 37b7…` |
| SHA-3 | `sha3-256:37b7…` · `SHA3-256 (filename) = 37b7…` |
| BLAKE3 | `blake3:37b7…` · `BLAKE3 (filename) = 37b7…` |
| CRC32 | `crc32:1a2b3c4d` |
| `sha256sum` output line | `<hex>  filename` |
| Bare hex | `a948904f…` |

- If the clipboard mentions an algorithm that wasn't computed (e.g. `sha1:…`), it is computed and matched automatically.
- **Bare hex matches by length in order**: when one length maps to several algorithms (e.g. 64 digits = SHA256 / SHA3-256 / BLAKE3), already computed results are checked first; if none matches, the next candidate is computed one round at a time from the most common algorithm onward (SHA-2 → SHA-3 → BLAKE3) and stops on the first match, with a progress bar and `第 r/t 轮` (round r of t) notice.
- If the clipboard holds an image, a file or no recognizable hash, it just prints a short notice without affecting the normal output.

<details>
<summary>Edge cases and details (click to expand)</summary>

<br>

- **Case, whitespace, line breaks**: ignored; an algorithm prefix embedded in a sentence is recognized too (e.g. `校验值 sha256:37b7… 请核对`).
- **Bare hex**: algorithm inferred from length (32=MD5, 40=SHA1, 56=SHA224 / SHA3-224, 64=SHA256 / SHA3-256 / BLAKE3, 96=SHA384 / SHA3-384, 128=SHA512 / SHA3-512), and it must start the line (a leading `#` is allowed). When several algorithms share the length they are matched from the most common one onward: already computed results are checked first, then the next candidate is computed round by round and stops on the first match (with the default algorithms, a bare 64-digit hash checks SHA256 first, then computes SHA3-256, then BLAKE3 only if still unmatched). You can also use an algorithm prefix (e.g. `sha3-256:…`, `blake3:…`) or `-a`.
- **CRC32**: IEEE 802.3 (the same algorithm as zlib / PKZIP; non-cryptographic). Only the prefixed, exactly 8-hex-digit form is recognized (`crc32:1a2b3c4d`, `CRC-32 = 1A2B3C4D`, `CRC32 (firmware.bin) = 1a2b3c4d`); **bare 8-digit hex is not recognized**, to avoid false positives in ordinary text.
- **Results**: match → the row is highlighted + `✅ 与剪贴板一致`, and the summary shows `✅ SHA256 一致`; mismatch → `❌ SHA256 不一致（剪贴板: …）`; a bare hash that mismatches every same-length candidate shows `❌ 裸哈希与同长度候选均不一致（已依次尝试: …）`.
- **Unsupported algorithms** (e.g. `blake2b:`): yellow notice, not an error.

</details>

## Windows GUI

Windows-only graphical version (`gui/`, `windowsgui` subsystem, no console window), shipped with the Windows archive as `file-hasher-gui.exe`. It shares the same hashing implementations and argument semantics as the CLI; the window is custom-drawn with Win32 GDI, has no third-party dependencies, and runs from a single file.

- **File info**: file name, full path, size, modification time
- **Parallel computation + progress bar**: MD5 / SHA256 / SHA512 by default (`-a` selects others); the window opens immediately showing 「计算中…」 per algorithm and a stage label with a graphical progress bar at the bottom (e.g. 「正在计算 … 45%」, 「裸哈希依次匹配（第 1/2 轮）：SHA3-256 … 45%」), then refreshes when background hashing finishes
- **Copy**: one row per algorithm with a Copy button on the right; 「复制全部」 at the bottom copies `algorithm: hash` lines; a brief 「已复制 XXX」 toast appears after copying
- **Clipboard matching**: same parsing rules as the CLI (algorithm prefixes, bare hex, `sha256sum` lines, ...); bare hex is matched from the most common same-length algorithm onward (stops on first match) with a stage label and progress bar while computing; matching rows are highlighted and tagged `✓ 与剪贴板一致`, with a summary at the bottom; prefixed algorithms found in the clipboard but not requested are computed automatically
- **Appearance**: follows the system light / dark theme (via `AppsUseLightTheme`), Win11 rounded corners and title bar color (DWM), DPI aware, button hover highlight, <kbd>Esc</kbd> to close; long hashes wrap automatically; with many algorithms or on a small screen the window height is capped to the work area and a vertical scrollbar appears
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

## Windows context menu

The tool comes with a menu installer (writes to the current user registry `HKCU\Software\Classes\*\shell\FileHasher`, no administrator rights required). There is **one single context-menu entry**, configured in one of two modes:

```bat
:: Regular (default): menu shows "查看文件哈希（常规）" — MD5 + SHA256 + SHA512, matched against the clipboard
file-hasher.exe -install-menu

:: All: menu shows "查看文件哈希（全部）" — every supported algorithm (including SHA-3 and BLAKE3)
file-hasher.exe -install-menu all

:: Remove the menu entry
file-hasher.exe -uninstall-menu
```

- Re-running `-install-menu` **overwrites** the previous configuration with the new mode (e.g. installing 「常规」 first and then running `-install-menu all` switches to 「全部」)
- If `file-hasher-gui.exe` (the GUI version, see [Windows GUI](#windows-gui); Windows file names are case-insensitive) exists in the same directory, the menu entry points to it (custom-drawn window, copy support, no console); otherwise it uses a `conhost.exe`-hosted console build (avoids the Windows Terminal cold start)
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

## Environment variables

<details>
<summary>Want to see which engine your CPU actually enables? Set HASH_DEBUG=1 (click to expand)</summary>

<br>

With the environment variable `HASH_DEBUG=1` set, the program prints the enabled engine to stderr, for example:

```text
[engine] Go 标准库 + AVX2 SHA224/SHA256/SHA384/SHA512 汇编
```

On CPUs without AVX2 or in `-tags purego` builds it prints `[engine] Go 标准库`.

</details>

## Prebuilt releases

Download the archive for your platform from [Releases](https://github.com/Ausli/file-hasher/releases/latest), unzip, and run (bundled with `README.md`, `README.en.md`, `LICENSE`, `NOTICE` and `APACHE-LICENSE-2.0.txt`):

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

Pure-Go build (no assembly at all; BLAKE3 also uses its generic pure-Go path):

```sh
CGO_ENABLED=0 go build -tags purego -trimpath -ldflags "-s -w" -o file-hasher .
```

## License

Main project: [MIT](../LICENSE) (© richsnow).

Third-party code: `internal/hashing/sha256_openssl_avx2_amd64.s` and `internal/hashing/sha512_openssl_avx2_amd64.s` are translated from OpenSSL 4.1.1 (Apache-2.0; upstream tag/commit, generation commands, original assembly SHA-256 and change notes are in [NOTICE](../NOTICE)); full license text in [APACHE-LICENSE-2.0.txt](../APACHE-LICENSE-2.0.txt). BLAKE3 uses `lukechampine.com/blake3` v1.5.3 in normal builds (MIT, with indirect dependency `github.com/klauspost/cpuid/v2`, MIT); `-tags purego` builds use a vendored pure-Go subset under `internal/blake3` (MIT, see `internal/blake3/UPSTREAM.md`); copyright and full license text are in [NOTICE](../NOTICE).

---

<div align="center">

If this little tool helps you, a ⭐ Star would be appreciated.

</div>
