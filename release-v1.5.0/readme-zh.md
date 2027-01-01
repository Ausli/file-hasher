**核心哈希（AVX2 路径，对比 OpenSSL 3.5.5）**

| 算法 | file-hasher | OpenSSL 3.5.5 | 相对 |
| :--- | ---: | ---: | ---: |
| SHA-256 | 459 MB/s | 458 MB/s | 100% |
| SHA-384 | 711 MB/s | 723 MB/s | 98% |
| SHA-512 | 710 MB/s | 723 MB/s | 98% |
| MD5 | 671 MB/s | 677 MB/s | 99% |

**Windows 端到端（对比 OpenHashTab）**

| 场景 | 理论上界 | file-hasher | 上界占比 | OpenHashTab | 上界占比 | 相对 |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 1511 MB/s | 1422 MB/s | 94% | 1463 MB/s | 97% | 97% |
| 单文件 1 GiB · 三算法 | 674 MB/s | 512 MB/s | 76% | 416 MB/s | 62% | 123% |
| 多文件 1 GiB · SHA-256 `-g` | 5695 MB/s | 3793 MB/s | 67% | 3227 MB/s | 57% | 118% |
| 多文件 1 GiB · 三算法 `-g` | 796 MB/s | 788 MB/s | 99% | 609 MB/s | 77% | 129% |
| 多文件 1 GiB · 三算法 `-c` | 796 MB/s | 776 MB/s | 97% | 614 MB/s | 77% | 126% |
| 小文件 256 MiB · SHA-256 `-g` | 5695 MB/s | 2560 MB/s | 45% | 2091 MB/s | 37% | 122% |
| 小文件 256 MiB · 三算法 `-g` | 796 MB/s | 692 MB/s | 87% | 549 MB/s | 69% | 126% |
| 小文件 256 MiB · 三算法 `-c` | 796 MB/s | 610 MB/s | 77% | 557 MB/s | 70% | 109% |

<sub>测量于 2027-01-01；核心哈希：AMD EPYC 7763 64-Core Processor，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 3.5.5；Windows 端到端：AMD EPYC 7763 64-Core Processor，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515。比值为同机配对/交替测量中位数，与硬件无关；绝对值仅供参考。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub><br>
<sub>理论上界：同机同实现纯内存哈希上限（单文件取最慢单算法单核吞吐，多文件取 4 线程纯内存吞吐；忽略 I/O、系统调用、调度、清单输出与进程启动）。</sub>
