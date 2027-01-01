**Core hashing (AVX2 path vs OpenSSL 3.5.5)**

| Algorithm | file-hasher | OpenSSL 3.5.5 | Relative |
| :--- | ---: | ---: | ---: |
| SHA-256 | 525 MB/s | 524 MB/s | 100% |
| SHA-384 | 842 MB/s | 833 MB/s | 101% |
| SHA-512 | 843 MB/s | 833 MB/s | 101% |
| MD5 | 766 MB/s | 774 MB/s | 99% |

**Windows end-to-end (vs OpenHashTab)**

| Scenario | Upper bound | file-hasher | % of bound | OpenHashTab | % of bound | Relative |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1506 MB/s | 1384 MB/s | 92% | 1383 MB/s | 92% | 100% |
| Single 1 GiB · triple | 672 MB/s | 606 MB/s | 90% | 451 MB/s | 67% | 135% |
| Many files 1 GiB · SHA-256 `-g` | 5660 MB/s | 4267 MB/s | 75% | 3662 MB/s | 65% | 117% |
| Many files 1 GiB · triple `-g` | 797 MB/s | 782 MB/s | 98% | 609 MB/s | 76% | 128% |
| Many files 1 GiB · triple `-c` | 797 MB/s | 776 MB/s | 97% | 611 MB/s | 77% | 127% |
| Small files 256 MiB · SHA-256 `-g` | 5660 MB/s | 2560 MB/s | 45% | 2238 MB/s | 40% | 114% |
| Small files 256 MiB · triple `-g` | 797 MB/s | 674 MB/s | 85% | 555 MB/s | 70% | 121% |
| Small files 256 MiB · triple `-c` | 797 MB/s | 595 MB/s | 75% | 548 MB/s | 69% | 109% |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 9V74 80-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 3.5.5; Windows end-to-end: AMD EPYC 7763 64-Core Processor                , 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515. Ratios are same-machine paired/interleaved medians and are hardware-independent; absolute throughput is for reference only. Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub><br>
<sub>Upper bound: same-machine pure-memory hashing limit with the same implementation (slowest single-core algorithm for single-file, 4-thread pure-memory throughput for multi-file; ignoring I/O, syscalls, scheduling, manifest output and process startup).</sub>
