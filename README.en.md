<div align="center">

# file-hasher

Zero-runtime-dependency file hash checker with clipboard matching and CLI checksum lists

<p>
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/release/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/github/release/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="Release" /></picture></a>
  <a href="https://github.com/Ausli/file-hasher/actions/workflows/ci.yml"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/ci/Ausli/file-hasher.svg?workflow=ci.yml&branch=main&variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7" /><img src="https://shieldcn.dev/github/ci/Ausli/file-hasher.svg?workflow=ci.yml&branch=main&variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a" alt="CI" /></picture></a>
  <a href="go.mod"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/Go-1.27%2B-60a5fa.svg?logo=go&variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/badge/Go-1.27%2B-2563eb.svg?logo=go&variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="Go" /></picture></a>
  <a href="LICENSE"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/license/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/github/license/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="License" /></picture></a>
</p>

<p>
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><strong>Download</strong></a>
  &nbsp;·&nbsp;
  <a href="docs/USAGE.en.md">Usage</a>
  &nbsp;·&nbsp;
  <a href="docs/DEVELOPMENT.md">Development</a>
  &nbsp;·&nbsp;
  <a href="README.md">简体中文</a>
</p>

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/gui-dark.png" />
  <img src="docs/gui.png" alt="file-hasher GUI" width="760" />
</picture>

<p><sub>Native Windows GUI · follows system light/dark theme automatically</sub></p>

</div>

<br />

| Copy and verify | One read, many algorithms | Lightweight, zero runtime dependencies |
| :--- | :--- | :--- |
| Automatically recognizes hashes in the clipboard (e.g. `sha256:`, bare hex, or `sha256sum` output) — no manual prefix fixes or eyeballing hex digits. | Reads the file once sequentially and computes multiple algorithms in parallel, supporting MD5, SHA-1, SHA-224, SHA-256, SHA-384, SHA-512, SHA-3 (224/256/384/512), BLAKE3, and CRC32. | Built with pure Go and zero runtime dependencies. Ships with a console-free Win32 GUI on Windows and a single context-menu entry. |

## Download

Download the archive for your platform from [Releases](https://github.com/Ausli/file-hasher/releases/latest) and unzip — ready to run:

- **Windows**: ~2 MB, includes `file-hasher.exe` and `file-hasher-gui.exe`
- **Linux / macOS**: under 1 MB, a single executable

> **Self-check**: copy the `sha256` value next to the release asset (or the matching `SHA256SUMS` line), then run `file-hasher <archive>`.

## Usage

```sh
file-hasher setup.exe                     # default MD5 / SHA256 / SHA512 + clipboard matching
file-hasher setup.exe -a SHA3-256,SHA256  # pick algorithms (SHA1, SHA-224/384, SHA3-*, BLAKE3, CRC32, ...)
file-hasher setup.exe -a SHA256 -nopause  # scripting: don't wait for a key press at the end
file-hasher -g dir/ -o SHA256SUMS         # generate a checksum file for files/directories (default SHA256)
file-hasher -g dir/ -a MD5,SHA256,SHA512 -o CHECKSUMS  # multiple algorithms in one read (one line per algorithm per file)
file-hasher -c SHA256SUMS                 # verify every listed file (exit 0 = all ok, 1 = failure)
```

Windows context menu (no administrator rights; prefers the GUI when `file-hasher-gui.exe` sits next to it):

```powershell
file-hasher.exe -install-menu             # install (default regular; add all for every algorithm)
file-hasher.exe -uninstall-menu           # remove
```

## Performance

Same-machine paired / interleaved medians; relative throughput (>100% means faster than the compared tool) and share of the theoretical upper bound.

<!-- bench:start -->
**Core hashing (AVX2 path vs OpenSSL 4.1.1)**

| Algorithm | file-hasher | OpenSSL 4.1.1 | Relative |
| :--- | ---: | ---: | ---: |
| SHA-256 | 431 MB/s | 455 MB/s | 97% |
| SHA-384 | 654 MB/s | 669 MB/s | 98% |
| SHA-512 | 652 MB/s | 677 MB/s | 97% |
| MD5 | 768 MB/s | 756 MB/s | 102% |

**Windows end-to-end (vs OpenHashTab)**

| Scenario | Upper bound | file-hasher | % of bound | OpenHashTab | % of bound | Relative |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 445 MB/s | 440 MB/s | 99% | 383 MB/s | 86% | 115% |
| Single 1 GiB · triple | 445 MB/s | 408 MB/s | 92% | 354 MB/s | 79% | 115% |
| Many files 1 GiB · SHA-256 `-g` | 1830 MB/s | 1679 MB/s | 92% | 1420 MB/s | 78% | 118% |
| Many files 1 GiB · triple `-g` | 867 MB/s | 800 MB/s | 92% | 702 MB/s | 81% | 114% |
| Many files 1 GiB · triple `-c` | 867 MB/s | 853 MB/s | 98% | 739 MB/s | 85% | 115% |
| Small files 256 MiB · SHA-256 `-g` | 1830 MB/s | 1113 MB/s | 61% | 1098 MB/s | 60% | 101% |
| Small files 256 MiB · triple `-g` | 867 MB/s | 692 MB/s | 80% | 623 MB/s | 72% | 111% |
| Small files 256 MiB · triple `-c` | 867 MB/s | 569 MB/s | 66% | 601 MB/s | 69% | 95% |

<sub>Measured on 2027-01-01; core hashing: i5-9300H, 8 threads, Windows, no SHA-NI, go1.27.5, OpenSSL 4.1.1; Windows end-to-end: i5-9300H, 8 threads, Windows, go1.27.5, OpenHashTab 2a44515. Ratios are same-machine paired/interleaved medians and are hardware-independent; absolute throughput is for reference only. Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub><br>
<sub>Upper bound: same-machine pure-memory hashing limit with the same implementation (slowest single-core algorithm for single-file, 8-thread pure-memory throughput for multi-file; ignoring I/O, syscalls, scheduling, manifest output and process startup).</sub>
<!-- bench:end -->

## Docs

- [Full usage guide](docs/USAGE.en.md) — all options, GUI shortcuts, clipboard rules, manual registry keys, `HASH_DEBUG=1`, build from source
- [Development notes](docs/DEVELOPMENT.md) — performance vs OpenSSL, CPU dispatch strategy, architecture, tests and CI (in Chinese)

## License

MIT © richsnow, see [LICENSE](LICENSE). Third-party licenses and attribution: [NOTICE](NOTICE) and [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt) (OpenSSL SHA-2 assembly and BLAKE3 under MIT).
