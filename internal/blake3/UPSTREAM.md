# blake3（`-tags purego` 使用的纯 Go 子集）

来源：`lukechampine.com/blake3` v1.5.3（MIT，<https://github.com/lukechampine/blake3>），
Copyright (c) 2020 Luke Champine；许可证见同目录 `LICENSE`。

## 用途

- 正常构建：`internal/hashing/blake3_normal.go` 直接导入上游模块 `lukechampine.com/blake3`
  （AVX2/AVX-512/NEON 汇编 + `cpuid` CPU 检测）。
- `-tags purego` 构建：`internal/hashing/blake3_purego.go` 导入本目录，只包含上游的通用纯 Go
  实现，不编译任何汇编，也不依赖 `cpuid`。

本目录只收录纯 Go 所需文件：`blake3.go`、`bao/bao.go`、`guts/compress.go`、
`guts/compress_generic.go`、`guts/node.go`，以及 `guts/compress_pure.go`。

## 相对上游的改动

1. 导入路径改为本仓库内部路径：
   - `blake3.go`：`lukechampine.com/blake3/{bao,guts}` → `github.com/Ausli/file-hasher/internal/blake3/{bao,guts}`，包导入注释同步修改
   - `bao/bao.go`：`lukechampine.com/blake3/guts` → `github.com/Ausli/file-hasher/internal/blake3/guts`
2. `guts/compress_pure.go` 由上游 `guts/compress_noasm.go` 复制并去掉 build tag（上游该文件只在
   非 amd64/arm64 平台编译；这里始终使用通用实现）。
3. 未收录上游的汇编文件（`compress_amd64.*`、`compress_arm64.*`）、`cpu_*.go`、测试与 `avo` 生成器。

## 升级步骤

1. 更新 `go.mod` 中的 `lukechampine.com/blake3` 版本
2. 从新版本模块复制上述纯 Go 文件并重放导入路径替换；同步 `guts/compress_noasm.go` 到
   `guts/compress_pure.go`（去掉 build tag）
3. 运行 `go test ./...`、`go test -tags purego ./...` 与 `go vet ./...`、`go vet -tags purego ./...`
   （CI 会校验 purego 依赖中不含 `cpuid` / 上游 `blake3` 模块，且内置 blake3 不含汇编文件）

若上游原生支持 `purego`，可删除本目录并统一改为模块依赖。
