# file-hasher

轻量的命令行 / 右键菜单文件哈希工具：默认计算 **MD5 + SHA256 + SHA512**，并自动与剪切板里的哈希文本比对、高亮一致项。单个原生可执行文件，无运行时依赖，支持 Windows / Linux / macOS。

## 功能

- **默认三算法**：MD5、SHA256、SHA512；可选 SHA1、SHA384（`-a` 指定）
- **多算法并行 + 单次读盘**：单读线程按 4 MB 分块读文件并广播给所有算法线程，读与算重叠
- **剪切板自动比对**：读取剪切板里的文本哈希，一致的算法整行高亮并标注 `✅ 与剪切板一致`
  - 支持 `sha256:37b7…`、`sha256 = 37b7…`、`SHA-512：37b7…`、`SHA256 (文件名) = 37b7…`、裸十六进制、`sha256sum` 输出行（`哈希  文件名`）
  - 剪切板里出现了某个算法（如 `sha1:…`）而本次没算它时，会自动补算
  - 剪切板是图片/文件、没有识别到哈希时只提示一句，不影响正常输出；`-noclipboard` 可跳过
- **自动选择最快的哈希实现**
  - Windows：优先加载 OpenSSL 的汇编实现（`libcrypto-4-x64.dll` / `libcrypto-3-x64.dll`，自动搜索 exe 目录、OpenSSL 安装目录、Git for Windows、PATH），找不到则退回 Go 标准库
  - Linux / macOS：使用 Go 标准库（内含 SHA-NI / ARMv8 SHA 等汇编实现，运行时自动选择）
- **对右键/双击友好**：在终端窗口里默认停在“按任意键退出...”，成功和报错都会停住；输出被重定向到管道/文件时不暂停、不输出颜色控制字符

## 安装

从 [Releases](../../releases) 下载对应平台的压缩包，解压即用。

自行编译（需要 Go 1.24+）：

```bash
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o file-hasher .
```

## 用法

```
file-hasher <文件路径> [选项]
```

| 选项 | 说明 |
|---|---|
| `-FilePath <路径>` | 文件路径（位置参数亦可，兼容 PowerShell 版写法） |
| `-a`, `-Algorithms <列表>` | 要计算的算法，逗号分隔，如 `-a SHA1,SHA256`；默认 `MD5,SHA256,SHA512` |
| `-nopause` | 结束时不等待按键（脚本 / 命令行调用） |
| `-noclipboard` | 不读取剪切板、不进行对比 |
| `-b <MB>` | 读缓冲大小，默认 4 MB |
| `-BufferSize <字节>` | 读缓冲大小，按字节计 |
| `-h`, `-help` | 显示帮助 |

示例：

```bash
file-hasher setup.exe                              # 默认 MD5 + SHA256 + SHA512，并对比剪切板
file-hasher -FilePath "D:\downloads\setup.exe"     # 命名参数写法
file-hasher setup.exe -a MD5,SHA1,SHA256,SHA384,SHA512
file-hasher setup.exe -a SHA256 -nopause
```

输出示例（剪切板里是 `sha256:a948904f...` 时）：

```
🔒 哈希值结果
MD5     : 6F5902AC237024BDD0C176CB93063DC4
SHA256  : A948904F2F0F479B8F8197694B30184B0D2ED1C1CD2A1EC0FB85D299A192A447  ✅ 与剪切板一致
SHA512  : DB3974A97F2407B7CAE1AE637C003068...

📋 剪切板对比
   ✅ SHA256 一致
```

## Windows 右键菜单

工具自带菜单安装命令（写入当前用户注册表 `HKCU\Software\Classes\*\shell\FileHasher`，无需管理员权限）。
右键菜单**只有一个入口**，行为二选一：

```bat
:: 常规（默认）：菜单显示「查看文件哈希（常规）」，计算 MD5 + SHA256 + SHA512 并对比剪切板
file-hasher.exe -install-menu

:: 全部：菜单显示「查看文件哈希（全部）」，计算 MD5 + SHA1 + SHA256 + SHA384 + SHA512
file-hasher.exe -install-menu all

:: 移除菜单项
file-hasher.exe -uninstall-menu
```

- 重复执行 `-install-menu` 会用新模式**覆盖**之前的配置（例如先装了「常规」，再执行 `-install-menu all` 就切换为「全部」）。
- 命令行里的 `-a` 始终优先于菜单配置：`file-hasher.exe 文件 -a SHA256` 只算 SHA256。
- 注册表命令里记录的是当前 exe 的完整路径，移动 exe 后重新执行一次 `-install-menu` 即可。

不想用安装命令时也可以手动写入注册表（`reg add` 的 `/d` 内容按实际路径修改）：

```bat
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "MUIVerb" /d "查看文件哈希（常规）" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher" /v "Icon" /d "imageres.dll,-102" /f
reg add "HKCU\Software\Classes\*\shell\FileHasher\command" /ve /d "\"C:\Tools\file-hasher.exe\" -FilePath \"%1\"" /f
```

资源管理器会把 `%1` 替换成被右键文件的完整路径。

## 环境变量

| 变量 | 作用 |
|---|---|
| `HASH_DEBUG=1` | 在 stderr 打印实际使用的引擎（OpenSSL 版本与 DLL 路径，或 Go 标准库） |
| `HASH_OPENSSL_DLL=<路径>` | （Windows）强制使用指定的 libcrypto DLL |
| `HASH_ENGINE=go` / `openssl` | （Windows）强制指定哈希引擎 |

## 性能

256 MB 文件，默认三算法（MD5 + SHA256 + SHA512），i5-9300H（4 核，无 SHA-NI）：

| 引擎 | 耗时 |
|---|---|
| OpenSSL 4.1.1（`libcrypto-4-x64.dll`） | 0.72–0.83 s |
| OpenSSL 3.5.0 | 0.67–0.72 s |
| OpenSSL 3.2.4（Git for Windows 自带） | 0.70–0.73 s |
| Go 标准库 | 0.85–0.87 s |

说明：

- MD5 / SHA-1 / SHA-2 的单条消息是 Merkle–Damgård 串行链，**单个文件的同一个算法无法拆到多核**；能并行的只有不同算法，所以总耗时 ≈ 最慢那个算法（SHA-256）的单核速度。
- 没有 SHA-NI 硬件指令的 CPU（如 Coffee Lake）上，SHA-256 单核约 0.35–0.4 GB/s 已是 OpenSSL 汇编实现的水平；在带 SHA-NI 的 CPU（Intel Ice Lake 及以后大核 / AMD Zen 及以后）上会自动启用硬件指令，SHA-256 可达 1.5–2 GB/s。
- 想再快只能换可并行的算法（如 BLAKE3，但摘要与标准 SHA-256 不兼容），或批量多文件时按文件并行。

## 工作原理

1. `computeHashes` 启动一个读线程 + 每个算法一个工作线程；读线程每读满一块（默认 4 MB）就把同一份数据发给所有工作线程，再读下一块（通道容量 2，内存有界），读盘与计算重叠。
2. 每个工作线程用各自的哈希实例（OpenSSL EVP 或 Go 标准库）增量更新，结束后输出大写十六进制。
3. 剪切板文本由一组正则识别出 `(算法, 哈希)` 候选，与计算结果按算法比对（不区分大小写）；一致的算法在输出时整行高亮。

## 开发

```bash
go vet ./...
go test ./... -v
```

`.github/workflows/ci.yml` 会在 Ubuntu / Windows / macOS 上运行单元测试和冒烟测试，并交叉编译 5 个平台的产物；推送 `v*` 标签时自动打包并创建 GitHub Release（附 `SHA256SUMS`）。

## 许可证

[MIT](LICENSE)
