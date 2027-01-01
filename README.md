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

每张表为同机配对 / 交替测量的中位数：核心哈希为 AVX2 路径微基准，端到端为生产路径。表中列出相对吞吐（对比对象 = 100%）与 95% CI，≈ 表示 CI 跨过 100%；吞吐后括号为理论上界占比。比值随 CPU / runner 变化（表题标注本次测量的 CPU），不同表可能来自不同机器，绝对值请勿跨表比较。

<!-- bench:start -->
**核心哈希（AVX2 路径，对比 OpenSSL 4.1.1；AMD EPYC 7763 64-Core Processor）**

| 算法 | file-hasher | OpenSSL 4.1.1 | 相对 | 95% CI |
| :--- | ---: | ---: | ---: | ---: |
| SHA-256 | 457 MB/s | 459 MB/s | ≈99.6% | 99.4–100.0 |
| SHA-384 | 711 MB/s | 724 MB/s | 98.3% | 98.1–98.3 |
| SHA-512 | 711 MB/s | 724 MB/s | 98.2% | 98.1–98.3 |
| MD5 | 672 MB/s | 679 MB/s | 99.1% | 99.0–99.1 |

**Windows 端到端（对比 OpenHashTab；AMD EPYC 7763 64-Core Processor）**

| 场景 | 理论上界 | file-hasher | OpenHashTab | 相对 | 95% CI |
| :--- | ---: | ---: | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 1506 MB/s | 1418 MB/s (94%) | 1454 MB/s (97%) | 97.5% | 95.4–99.1 |
| 单文件 1 GiB · 三算法 | 663 MB/s | 595 MB/s (90%) | 445 MB/s (67%) | 133.7% | 130.0–135.7 |
| 多文件 1 GiB · SHA-256 `-g` | 5646 MB/s | 4299 MB/s (76%) | 3790 MB/s (67%) | 113.4% | 111.6–114.1 |
| 多文件 1 GiB · 三算法 `-g` | 796 MB/s | 775 MB/s (97%) | 608 MB/s (76%) | 127.5% | 126.0–128.0 |
| 多文件 1 GiB · 三算法 `-c` | 796 MB/s | 769 MB/s (97%) | 609 MB/s (76%) | 126.4% | 126.2–127.8 |
| 小文件 256 MiB · SHA-256 `-g` | 5646 MB/s | 2838 MB/s (50%) | 2165 MB/s (38%) | 131.1% | 129.1–133.2 |
| 小文件 256 MiB · 三算法 `-g` | 796 MB/s | 680 MB/s (85%) | 550 MB/s (69%) | 123.6% | 122.7–124.3 |
| 小文件 256 MiB · 三算法 `-c` | 796 MB/s | 597 MB/s (75%) | 548 MB/s (69%) | 108.9% | 107.5–109.7 |

<sub>测量于 2027-01-01；核心哈希：AMD EPYC 7763 64-Core Processor，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 4.1.1；端到端：AMD EPYC 7763 64-Core Processor，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515</sub><br>
<sub>相对以对比对象为 100%（≈ 表示 95% CI 跨过 100%）；95% CI 列为单次运行内逐轮配对 bootstrap 的 95% 置信区间（%）；吞吐后括号为上界占比。比值随 CPU/runner 变化，绝对值勿跨表比较。上界=同机同实现纯内存极限（单文件取最慢单算法单核，多文件取 4 线程；忽略 I/O、调度、清单与启动）。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub>
<!-- bench:end -->

## 文档

- [完整使用说明](docs/USAGE.md) — 全部参数、GUI 快捷键、剪贴板规则、手动注册表、`HASH_DEBUG=1`、源码编译
- [开发与实现细节](docs/DEVELOPMENT.md) — 性能对照 OpenSSL、CPU 调度策略、架构、测试与 CI

## 许可证

MIT © richsnow，见 [LICENSE](LICENSE)。第三方代码许可与署名见 [NOTICE](NOTICE) 与 [APACHE-LICENSE-2.0.txt](APACHE-LICENSE-2.0.txt)（含 OpenSSL SHA-2 汇编与 BLAKE3 的 MIT 许可）。
