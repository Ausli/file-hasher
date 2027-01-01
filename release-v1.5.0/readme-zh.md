**核心哈希（AVX2 路径，对比 OpenSSL 3.5.5；AMD EPYC 9V45 96-Core Processor）**

| 算法 | file-hasher | OpenSSL 3.5.5 | 相对 | 95% CI |
| :--- | ---: | ---: | ---: | ---: |
| SHA-256 | 762 MB/s | 763 MB/s | ≈100.0% | 99.0–100.3 |
| SHA-384 | 1227 MB/s | 1228 MB/s | ≈100.0% | 99.9–100.1 |
| SHA-512 | 1226 MB/s | 1227 MB/s | ≈99.8% | 99.4–100.0 |
| MD5 | 942 MB/s | 949 MB/s | 99.3% | 99.2–99.4 |

**Windows 端到端（对比 OpenHashTab；AMD EPYC 9V74 80-Core Processor）**

| 场景 | 理论上界 | file-hasher | OpenHashTab | 相对 | 95% CI |
| :--- | ---: | ---: | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 1720 MB/s | 1652 MB/s (96%) | 1679 MB/s (98%) | 98.4% | 98.1–98.4 |
| 单文件 1 GiB · 三算法 | 770 MB/s | 699 MB/s (91%) | 521 MB/s (68%) | 134% | 129–137 |
| 多文件 1 GiB · SHA-256 `-g` | 6644 MB/s | 5059 MB/s (76%) | 4765 MB/s (72%) | 106.2% | 105.1–106.5 |
| 多文件 1 GiB · 三算法 `-g` | 922 MB/s | 909 MB/s (99%) | 701 MB/s (76%) | 129.6% | 129.2–130.1 |
| 多文件 1 GiB · 三算法 `-c` | 922 MB/s | 907 MB/s (98%) | 701 MB/s (76%) | 129.4% | 128.8–130.4 |
| 小文件 256 MiB · SHA-256 `-g` | 6644 MB/s | 3217 MB/s (48%) | 2656 MB/s (40%) | 121% | 120–122 |
| 小文件 256 MiB · 三算法 `-g` | 922 MB/s | 787 MB/s (85%) | 628 MB/s (68%) | 125.2% | 124.4–125.4 |
| 小文件 256 MiB · 三算法 `-c` | 922 MB/s | 681 MB/s (74%) | 630 MB/s (68%) | 108.1% | 107.3–109.1 |

<sub>测量于 2027-01-01；核心哈希：AMD EPYC 9V45 96-Core Processor，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 3.5.5；端到端：AMD EPYC 9V74 80-Core Processor，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515</sub><br>
<sub>相对以对比对象为 100%（≈ 表示 95% CI 跨过 100%）；95% CI 列为单次运行内逐轮配对 bootstrap 的 95% 置信区间（%）；吞吐后括号为上界占比。比值随 CPU/runner 变化，绝对值勿跨表比较。上界=同机同实现纯内存极限（单文件取最慢单算法单核，多文件取 4 线程；忽略 I/O、调度、清单与启动）。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub>
