<p align="right">
  <b>简体中文</b> · <a href="README.en.md">English</a>
</p>

# file-hasher

**单文件、零依赖、剪贴板自动比对的文件哈希校验工具。**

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
  <sub>自动跟随系统深浅色主题 · 截图随系统/浏览器外观切换</sub>
</p>

---

- **复制即校验**：自动识别剪贴板里的哈希值（如 `sha256:...`、裸 hex、`sha256sum` 输出行等），无需手动去前缀或肉眼逐位对齐。
- **轻且快**：`CGO_ENABLED=0` 单文件零依赖；单次顺序读盘多算法并行，Windows 另附无黑框原生 GUI。
- **克制集成**：支持 `MD5` / `SHA1` / `SHA224` / `SHA256` / `SHA384` / `SHA512` / `CRC32`；Windows 右键菜单仅占一个入口。

## 适合谁

| 适合 | 暂不适合 |
| :--- | :--- |
| 下载文件后复制校验值，想立刻对比结果 | 批量校验目录或自动校验 `SHA256SUMS` 清单 |
| 一次算多个算法，不想把大文件读多遍 | 需要 `BLAKE3` / `xxHash` / `SHA-3` 等算法 |
| Windows 想要轻量 GUI + 单入口右键菜单 | 需要 macOS / Linux 图形界面 |

## 下载

前往 [**Releases**](https://github.com/Ausli/file-hasher/releases/latest) 下载对应平台压缩包，解压即用（Windows / Linux / macOS）。

> 校验压缩包：点击 Release 页面资产右侧的 `sha256` 复制图标（或复制 `SHA256SUMS` 对应行），然后运行 `file-hasher <压缩包>`。

## 常用用法

```sh
file-hasher setup.exe                     # 默认计算 MD5 / SHA256 / SHA512 并对比剪贴板
file-hasher setup.exe -a SHA1,SHA256      # 指定算法（可选 SHA1/SHA224/SHA384/CRC32）
file-hasher setup.exe -a SHA256 -nopause  # 脚本调用：结束不等待按键
```

Windows 右键菜单（无需管理员；同目录存在 `file-hasher-gui.exe` 时自动优先调用 GUI）：

```powershell
file-hasher.exe -install-menu             # 安装（默认 regular；传入 all 启用全部算法）
file-hasher.exe -uninstall-menu           # 卸载
```

## 更多文档

- [完整使用说明（`docs/USAGE.md`）](docs/USAGE.md) — 全部参数、GUI 说明、剪贴板解析细则、手动注册表、`HASH_DEBUG=1`、源码编译
- [开发与实现细节（`docs/DEVELOPMENT.md`）](docs/DEVELOPMENT.md) — 性能对照、CPU 调度策略、架构、测试与 CI

## 许可证

MIT © richsnow，详见 [`LICENSE`](LICENSE)。第三方代码许可与署名见 [`APACHE-LICENSE-2.0.txt`](APACHE-LICENSE-2.0.txt) 与 [`NOTICE`](NOTICE)。
