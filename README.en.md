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

Each table uses same-machine paired / interleaved medians: core hashing is an AVX2-path microbenchmark and end-to-end uses the production dispatch path. Tables list relative throughput (peer = 100%) and its 95% CI; ≈ marks a CI crossing 100%, and parenthesised percentages give the share of the upper bound. Ratios vary with CPU/runner (each table title names the CPU), and tables may come from different machines — do not compare absolute MB/s across tables.

<!-- bench:start -->
**Core hashing (AVX2 path vs OpenSSL 4.1.1; AMD EPYC 7763 64-Core Processor)**

| Algorithm | file-hasher | OpenSSL 4.1.1 | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: |
| SHA-256 | 457 MB/s | 459 MB/s | ≈99.6% | 99.4–100.0 |
| SHA-384 | 711 MB/s | 724 MB/s | 98.3% | 98.1–98.3 |
| SHA-512 | 711 MB/s | 724 MB/s | 98.2% | 98.1–98.3 |
| MD5 | 672 MB/s | 679 MB/s | 99.1% | 99.0–99.1 |

**Windows end-to-end (vs OpenHashTab; AMD EPYC 7763 64-Core Processor)**

| Scenario | Upper bound | file-hasher | OpenHashTab | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1506 MB/s | 1418 MB/s (94%) | 1454 MB/s (97%) | 97.5% | 95.4–99.1 |
| Single 1 GiB · triple | 663 MB/s | 595 MB/s (90%) | 445 MB/s (67%) | 133.7% | 130.0–135.7 |
| Many files 1 GiB · SHA-256 `-g` | 5646 MB/s | 4299 MB/s (76%) | 3790 MB/s (67%) | 113.4% | 111.6–114.1 |
| Many files 1 GiB · triple `-g` | 796 MB/s | 775 MB/s (97%) | 608 MB/s (76%) | 127.5% | 126.0–128.0 |
| Many files 1 GiB · triple `-c` | 796 MB/s | 769 MB/s (97%) | 609 MB/s (76%) | 126.4% | 126.2–127.8 |
| Small files 256 MiB · SHA-256 `-g` | 5646 MB/s | 2838 MB/s (50%) | 2165 MB/s (38%) | 131.1% | 129.1–133.2 |
| Small files 256 MiB · triple `-g` | 796 MB/s | 680 MB/s (85%) | 550 MB/s (69%) | 123.6% | 122.7–124.3 |
| Small files 256 MiB · triple `-c` | 796 MB/s | 597 MB/s (75%) | 548 MB/s (69%) | 108.9% | 107.5–109.7 |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 7763 64-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 4.1.1; end-to-end: AMD EPYC 7763 64-Core Processor, 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515</sub><br>
<sub>Relative uses the peer as 100% (≈ marks a 95% CI crossing 100%); the 95% CI column is the within-run paired-round bootstrap interval (%); parenthesised percentages are the share of the upper bound. Ratios vary with CPU/runner — do not compare absolute MB/s across tables. Upper bound = same-machine pure-memory limit with the same implementation (slowest single-core algorithm for single-file, 4-thread for multi-file; ignoring I/O, scheduling, manifests and startup). Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub>
<!-- bench:end -->

## Docs

- [Full usage guide](docs/USAGE.en.md) — all options, GUI shortcuts, clipboard rules, manual registry keys, `HASH_DEBUG=1`, build from source
- [Development notes](docs/DEVELOPMENT.md) — performance vs OpenSSL, CPU dispatch strategy, architecture, tests and CI (in Chinese)

## License

MIT © richsnow, see [LICENSE](LICENSE). Third-party licenses and attribution: [NOTICE](NOTICE) and [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt) (OpenSSL SHA-2 assembly and BLAKE3 under MIT).
