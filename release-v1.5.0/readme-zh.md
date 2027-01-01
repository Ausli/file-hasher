**核心哈希（AVX2 路径，对比 OpenSSL 3.5.5）**

| 算法 | file-hasher | OpenSSL 3.5.5 | 相对 |
| :--- | ---: | ---: | ---: |
| SHA-256 | 524 MB/s | 524 MB/s | 100% |
| SHA-384 | 843 MB/s | 833 MB/s | 101% |
| SHA-512 | 841 MB/s | 833 MB/s | 101% |
| MD5 | 766 MB/s | 773 MB/s | 99% |

**Windows 端到端（对比 OpenHashTab）**

| 场景 | file-hasher | OpenHashTab | 相对 |
| :--- | ---: | ---: | ---: |
| 单文件 1 GiB · SHA-256 | 1313 MB/s | 1344 MB/s | 98% |
| 单文件 1 GiB · 三算法 | 515 MB/s | 475 MB/s | 108% |
| 多文件 1 GiB · SHA-256 `-g` | 2926 MB/s | 2645 MB/s | 111% |
| 多文件 1 GiB · 三算法 `-g` | 706 MB/s | 634 MB/s | 111% |
| 多文件 1 GiB · 三算法 `-c` | 701 MB/s | 638 MB/s | 110% |
| 小文件 256 MiB · SHA-256 `-g` | 2327 MB/s | 2300 MB/s | 101% |
| 小文件 256 MiB · 三算法 `-g` | 624 MB/s | 598 MB/s | 104% |
| 小文件 256 MiB · 三算法 `-c` | 557 MB/s | 599 MB/s | 93% |

<sub>测量于 2027-01-01；核心哈希：AMD EPYC 9V74 80-Core Processor，4 线程，Linux (ubuntu-latest)，支持 SHA-NI（对比强制走 AVX2），go1.27.5，OpenSSL 3.5.5；Windows 端到端：INTEL(R) XEON(R) PLATINUM 8573C，4 线程，Windows (windows-latest)，go1.27.5，OpenHashTab 2a44515。比值为同机配对/交替测量中位数，与硬件无关；绝对值仅供参考。完整数据见 [开发与实现细节](docs/DEVELOPMENT.md#性能)。</sub>
