<div align="center">

# file-hasher

零运行时依赖、剪贴板自动比对的文件哈希校验工具（单文件 + CLI 多文件校验清单）

<p>
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/release/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/github/release/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="Release" /></picture></a>
  <a href="https://github.com/Ausli/file-hasher/actions/workflows/ci.yml"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/ci/Ausli/file-hasher.svg?workflow=ci.yml&branch=main&variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7" /><img src="https://shieldcn.dev/github/ci/Ausli/file-hasher.svg?workflow=ci.yml&branch=main&variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a" alt="CI" /></picture></a>
  <a href="go.mod"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/badge/Go-1.27%2B-60a5fa.svg?logo=go&variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/badge/Go-1.27%2B-2563eb.svg?logo=go&variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="Go" /></picture></a>
  <a href="LICENSE"><picture><source media="(prefers-color-scheme: dark)" srcset="https://shieldcn.dev/github/license/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=dark&labelTextColor=e4e4e7&valueColor=60a5fa" /><img src="https://shieldcn.dev/github/license/Ausli/file-hasher.svg?variant=outline&size=sm&font=jetbrains-mono&mode=light&labelTextColor=0f172a&valueColor=2563eb" alt="License" /></picture></a>
</p>

<p>
  <a href="https://github.com/Ausli/file-hasher/releases/latest"><strong>下载</strong></a>
  &nbsp;·&nbsp;
  <a href="docs/USAGE.md">使用文档</a>
  &nbsp;·&nbsp;
  <a href="docs/DEVELOPMENT.md">实现细节</a>
  &nbsp;·&nbsp;
  <a href="README.en.md">English</a>
</p>

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/gui-dark.png" />
  <img src="docs/gui.png" alt="file-hasher GUI" width="760" />
</picture>

<p><sub>Windows 原生 GUI · 自动跟随系统深浅色主题</sub></p>

</div>

<br />

| 复制即校验 | 单次读盘多算法 | 轻量零运行时依赖 |
| :--- | :--- | :--- |
| 自动识别剪贴板里的哈希值（如 `sha256:`、裸 hex 或 `sha256sum` 输出），无需手改前缀或肉眼对齐。 | 顺序读盘一次、多算法并行计算，支持 MD5、SHA-1、SHA-224、SHA-256、SHA-384、SHA-512、SHA-3（224/256/384/512）、BLAKE3 与 CRC32。 | 纯 Go 编译、零运行时依赖。Windows 附无黑框 Win32 GUI，右键菜单只占一个入口。 |

## 下载

前往 [Releases](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台压缩包，解压即用：

- **Windows**：约 2 MB，含 `file-hasher.exe` 与 `file-hasher-gui.exe`
- **Linux / macOS**：不到 1 MB，单文件可执行

> **自校验**：复制 Release 资产右侧的 `sha256` 值（或 `SHA256SUMS` 对应行），运行 `file-hasher <压缩包>`。

## 用法

```sh
file-hasher setup.exe                     # 默认计算 MD5 / SHA256 / SHA512 并对比剪贴板
file-hasher setup.exe -a SHA3-256,SHA256  # 指定算法（含 SHA1、SHA-224/384、SHA3-*、BLAKE3、CRC32 等可选）
file-hasher setup.exe -a SHA256 -nopause  # 脚本调用：结束不等待按键
file-hasher -g dir/ -o SHA256SUMS         # 多文件/目录生成校验文件（默认 SHA256）
file-hasher -g dir/ -a MD5,SHA256,SHA512 -o CHECKSUMS  # 一次读取生成多算法清单（每文件每算法一行）
file-hasher -c SHA256SUMS                 # 按校验文件逐文件校验（退出码 0=全过，1=有失败）
```

Windows 右键菜单（无需管理员；同目录有 `file-hasher-gui.exe` 时自动优先调用 GUI）：

```powershell
file-hasher.exe -install-menu             # 安装（默认 regular；加 all 启用全部算法）
file-hasher.exe -uninstall-menu           # 卸载
```

## 性能

同机配对 / 交替测量中位数，表中为相对吞吐（>100% 表示快于对比对象）与理论上界占比。

<!-- bench:start -->
**核心哈希（AVX2 路径，对比 OpenSSL 4.1.1）**

| 算法 | file-hasher | OpenSSL 4.1.1 | 相对 |
| :--- | ---: | ---: | ---: |
| SHA-256 | 431 MB/s | 455 MB/s | 97% |
| SHA-384 | 654 MB/s | 669 MB/s | 98% |
| SHA-512 | 652 MB/s | 677 MB/s | 97% |
| MD5 | 768 MB/s | 756 MB/s | 102% |

**Windows 端到端（对比 OpenHashTab）**

| 场景 | 理论上界 | file-hasher | 上界占比 | OpenHashTab | 上界占比 | 相对 |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 445 MB/s | 440 MB/s | 99% | 383 MB/s | 86% | 115% |
| 单文件 1 GiB · 三算法 | 445 MB/s | 408 MB/s | 92% | 354 MB/s | 79% | 115% |
| 多文件 1 GiB · SHA-256 `-g` | 1830 MB/s | 1679 MB/s | 92% | 1420 MB/s | 78% | 118% |
| 多文件 1 GiB · 三算法 `-g` | 867 MB/s | 800 MB/s | 92% | 702 MB/s | 81% | 114% |
| 多文件 1 GiB · 三算法 `-c` | 867 MB/s | 853 MB/s | 98% | 739 MB/s | 85% | 115% |
| 小文件 256 MiB · SHA-256 `-g` | 1830 MB/s | 1113 MB/s | 61% | 1098 MB/s | 60% | 101% |
| 小文件 256 MiB · 三算法 `-g` | 867 MB/s | 692 MB/s | 80% | 623 MB/s | 72% | 111% |
| 小文件 256 MiB · 三算法 `-c` | 867 MB/s | 569 MB/s | 66% | 601 MB/s | 69% | 95% |

<sub>测量于 2027-01-01；核心哈希：i5-9300H，8 线程，Windows，无 SHA-NI，go1.27.5，OpenSSL 4.1.1；Windows 端到端：i5-9300H，8 线程，Windows，go1.27.5，OpenHashTab 2a44515。比值为同机配对/交替测量中位数，与硬件无关；绝对值仅供参考。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub><br>
<sub>理论上界：同机同实现纯内存哈希上限（单文件取最慢单算法单核吞吐，多文件取 8 线程纯内存吞吐；忽略 I/O、系统调用、调度、清单输出与进程启动）。</sub>
<!-- bench:end -->

## 文档

- [完整使用说明](docs/USAGE.md) — 全部参数、GUI 快捷键、剪贴板规则、手动注册表、`HASH_DEBUG=1`、源码编译
- [开发与实现细节](docs/DEVELOPMENT.md) — 性能对照 OpenSSL、CPU 调度策略、架构、测试与 CI

## 许可证

MIT © richsnow，见 [LICENSE](LICENSE)。第三方代码许可与署名见 [NOTICE](NOTICE) 与 [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt)（含 OpenSSL SHA-2 汇编与 BLAKE3 的 MIT 许可）。
