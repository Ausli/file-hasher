<p align="right">
  <b>English</b> · <a href="README.md">简体中文</a>
</p>

# file-hasher

Single file, zero dependencies, file hashing with automatic clipboard matching.

[![Release](https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=0d9488&label=release)](https://github.com/Ausli/file-hasher/releases/latest)
[![CI](https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat&labelColor=f1f5f9&color=10b981&label=ci)](https://github.com/Ausli/file-hasher/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=0284c7&label=go)](go.mod)
[![License](https://img.shields.io/github/license/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=64748b&label=license)](LICENSE)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/gui-dark.png" />
  <img src="docs/gui.png" alt="file-hasher GUI" width="680" />
</picture>

<sub>Follows your system light/dark theme · screenshot switches with system/browser appearance</sub>

- **Copy and verify**: automatically recognizes hashes in the clipboard (`sha256:...`, bare hex, `sha256sum` output lines, etc.) — no manual prefix stripping or eyeballing hex digits.
- **Small and fast**: a single `CGO_ENABLED=0` binary with zero dependencies; one sequential read computes multiple algorithms in parallel, supporting `MD5` / `SHA1` / `SHA224` / `SHA256` / `SHA384` / `SHA512` / `CRC32`.
- **Restrained integration**: a native Windows GUI with no console window (custom-drawn with Win32), and a single context-menu entry.

## Download

Download the archive for your platform from [Releases](https://github.com/Ausli/file-hasher/releases/latest) and unzip — ready to run (Windows archive ~2 MB with `file-hasher.exe` and `file-hasher-gui.exe`; Linux / macOS under 1 MB).

To verify the archive itself: click the `sha256` copy icon next to the asset on the release page (or copy the matching line from `SHA256SUMS`), then run `file-hasher <archive>`.

## Usage

```sh
file-hasher setup.exe                     # default MD5 / SHA256 / SHA512 + clipboard matching
file-hasher setup.exe -a SHA1,SHA256      # pick algorithms (SHA1 / SHA224 / SHA384 / CRC32 are optional)
file-hasher setup.exe -a SHA256 -nopause  # scripting: don't wait for a key press at the end
```

Windows context menu (no administrator rights; prefers the GUI when `file-hasher-gui.exe` sits next to it):

```powershell
file-hasher.exe -install-menu             # install (default regular; add all for every algorithm)
file-hasher.exe -uninstall-menu           # remove
```

## Docs

- [Full usage guide](docs/USAGE.en.md) — options, GUI, clipboard rules, manual registry keys, `HASH_DEBUG=1`, build from source
- [Development notes](docs/DEVELOPMENT.md) — performance vs OpenSSL, CPU dispatch, architecture, tests and CI (in Chinese)

## License

MIT © richsnow, see [LICENSE](LICENSE). Third-party licenses and attribution: [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt) and [NOTICE](NOTICE).
