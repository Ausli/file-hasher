**核心哈希（AVX2 路径，对比 OpenSSL 3.5.5）**

| 算法 | file-hasher | OpenSSL 3.5.5 | 相对 |
| :--- | ---: | ---: | ---: |
| SHA-256 | 525 MB/s | 524 MB/s | 100% |
| SHA-384 | 842 MB/s | 833 MB/s | 101% |
| SHA-512 | 843 MB/s | 833 MB/s | 101% |
| MD5 | 766 MB/s | 774 MB/s | 99% |

**Windows 端到端（对比 OpenHashTab）**

| 场景 | 理论上界 | file-hasher | 上界占比 | OpenHashTab | 上界占比 | 相对 |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 1506 MB/s | 1384 MB/s | 92% | 1383 MB/s | 92% | 100% |
| 单文件 1 GiB · 三算法 | 672 MB/s | 606 MB/s | 90% | 451 MB/s | 67% | 135% |
| 多文件 1 GiB · SHA-256 `-g` | 5660 MB/s | 4267 MB/s | 75% | 3662 MB/s | 65% | 117% |
| 多文件 1 GiB · 三算法 `-g` | 797 MB/s | 782 MB/s | 98% | 609 MB/s | 76% | 128% |
| 多文件 1 GiB · 三算法 `-c` | 797 MB/s | 776 MB/s | 97% | 611 MB/s | 77% | 127% |
| 小文件 256 MiB · SHA-256 `-g` | 5660 MB/s | 2560 MB/s | 45% | 2238 MB/s | 40% | 114% |
| 小文件 256 MiB · 三算法 `-g` | 797 MB/s | 674 MB/s | 85% | 555 MB/s | 70% | 121% |
| 小文件 256 MiB · 三算法 `-c` | 797 MB/s | 595 MB/s | 75% | 548 MB/s | 69% | 109% |

<sub>测量于 2027-01-01；核心哈希：AMD EPYC 9V74 80-Core Processor，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 3.5.5；Windows 端到端：AMD EPYC 7763 64-Core Processor                ，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515。比值为同机配对/交替测量中位数，与硬件无关；绝对值仅供参考。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub><br>
<sub>理论上界：同机同实现纯内存哈希上限（单文件取最慢单算法单核吞吐，多文件取 4 线程纯内存吞吐；忽略 I/O、系统调用、调度、清单输出与进程启动）。</sub>
