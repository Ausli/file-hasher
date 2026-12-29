<p align="right">
  <b>English</b> · <a href="README.md">简体中文</a>
</p>

# file-hasher

**Single file, zero dependencies, file hashing with automatic clipboard matching.**

<p>
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><img src="https://img.shields.io/github/v/release/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=0d9488&label=release" alt="Release" /></a>
  <a href="https://github.com/Ausli/file-hasher/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Ausli/file-hasher/ci.yml?style=flat&labelColor=f1f5f9&color=10b981&label=ci" alt="CI" /></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=0284c7&label=go" alt="Go" /></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/Ausli/file-hasher?style=flat&labelColor=f1f5f9&color=64748b&label=license" alt="License" /></a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/gui-dark.png" />
    <img src="docs/gui.png" alt="file-hasher GUI" width="720" />
  </picture>
</p>
<p align="center">
  <sub>Follows your system light/dark theme · screenshot switches with system/browser appearance</sub>
</p>

---

- **Copy and verify**: automatically recognizes hashes in the clipboard (e.g. `sha256:...`, bare hex, `sha256sum` output lines) — no stripping prefixes or eyeballing hex digits.
- **Small and fast**: a single `CGO_ENABLED=0` binary with zero dependencies; one sequential read feeds all algorithms in parallel, plus a native Windows GUI with no console window.
- **Restrained integration**: supports `MD5` / `SHA1` / `SHA224` / `SHA256` / `SHA384` / `SHA512` / `CRC32`; a single Windows context-menu entry.

## Who it's for

| Good fit | Not a fit |
| :--- | :--- |
| Download a file, copy its checksum, and compare the result right away | Batch-verifying directories or checking `SHA256SUMS` manifests automatically |
| Compute several algorithms at once without reading a large file multiple times | Algorithms such as `BLAKE3` / `xxHash` / `SHA-3` |
| A lightweight GUI and a single context-menu entry on Windows | A graphical interface on macOS / Linux |

## Download

Download the archive for your platform from [**Releases**](https://github.com/Ausli/file-hasher/releases/latest) and unzip — ready to run (Windows / Linux / macOS).

> Verify an archive: click the `sha256` copy icon next to the asset on the release page (or copy the matching line from `SHA256SUMS`), then run `file-hasher <archive>`.

## Common usage

```sh
file-hasher setup.exe                     # default MD5 / SHA256 / SHA512 + clipboard matching
file-hasher setup.exe -a SHA1,SHA256      # pick algorithms (SHA1 / SHA224 / SHA384 / CRC32 are optional)
file-hasher setup.exe -a SHA256 -nopause  # scripting: don't wait for a key press at the end
```

Windows context menu (no administrator rights; prefers the GUI when `file-hasher-gui.exe` sits next to it):

```powershell
file-hasher.exe -install-menu             # install (default regular; pass all for every algorithm)
file-hasher.exe -uninstall-menu           # remove
```

## More docs

- [Full usage guide (`docs/USAGE.en.md`)](docs/USAGE.en.md) — all options, GUI, clipboard parsing rules, manual registry keys, `HASH_DEBUG=1`, build from source
- [Development notes (`docs/DEVELOPMENT.md`)](docs/DEVELOPMENT.md) — performance, CPU dispatch, architecture, tests and CI (in Chinese)

## License

MIT © richsnow, see [`LICENSE`](LICENSE). Third-party licenses and attribution: [`APACHE-LICENSE-2.0.txt`](APACHE-LICENSE-2.0.txt) and [`NOTICE`](NOTICE).
