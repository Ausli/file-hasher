# bench-results

CI 基准工作流 `.github/workflows/bench-sha256.yml` 的原始输出快照，每个 runner 一个文件：

| 文件 | Runner |
|---|---|
| `linux-1.txt` | ubuntu-latest (linux-1) |
| `linux-2.txt` | ubuntu-latest (linux-2) |
| `linux-3.txt` | ubuntu-latest (linux-3) |
| `windows-1.txt` | windows-latest (windows-1) |

每次工作流运行只更新对应 runner 的文件（CI 自动提交），历史版本见本分支提交历史。

本分支由原 `bench-results-linux-1/2/3`、`bench-results-windows-1` 四个分支合并而来（快照为 run 15，2026-12-29，对应实验基线 `b996d55`）。