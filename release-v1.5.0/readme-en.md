**Core hashing (AVX2 path vs OpenSSL 3.5.5)**

| Algorithm | file-hasher | OpenSSL 3.5.5 | Relative |
| :--- | ---: | ---: | ---: |
| SHA-256 | 459 MB/s | 458 MB/s | 100% |
| SHA-384 | 711 MB/s | 723 MB/s | 98% |
| SHA-512 | 710 MB/s | 723 MB/s | 98% |
| MD5 | 671 MB/s | 677 MB/s | 99% |

**Windows end-to-end (vs OpenHashTab)**

| Scenario | Upper bound | file-hasher | % of bound | OpenHashTab | % of bound | Relative |
| :--- | ---: | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1511 MB/s | 1422 MB/s | 94% | 1463 MB/s | 97% | 97% |
| Single 1 GiB · triple | 674 MB/s | 512 MB/s | 76% | 416 MB/s | 62% | 123% |
| Many files 1 GiB · SHA-256 `-g` | 5695 MB/s | 3793 MB/s | 67% | 3227 MB/s | 57% | 118% |
| Many files 1 GiB · triple `-g` | 796 MB/s | 788 MB/s | 99% | 609 MB/s | 77% | 129% |
| Many files 1 GiB · triple `-c` | 796 MB/s | 776 MB/s | 97% | 614 MB/s | 77% | 126% |
| Small files 256 MiB · SHA-256 `-g` | 5695 MB/s | 2560 MB/s | 45% | 2091 MB/s | 37% | 122% |
| Small files 256 MiB · triple `-g` | 796 MB/s | 692 MB/s | 87% | 549 MB/s | 69% | 126% |
| Small files 256 MiB · triple `-c` | 796 MB/s | 610 MB/s | 77% | 557 MB/s | 70% | 109% |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 7763 64-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 3.5.5; Windows end-to-end: AMD EPYC 7763 64-Core Processor, 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515. Ratios are same-machine paired/interleaved medians and are hardware-independent; absolute throughput is for reference only. Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub><br>
<sub>Upper bound: same-machine pure-memory hashing limit with the same implementation (slowest single-core algorithm for single-file, 4-thread pure-memory throughput for multi-file; ignoring I/O, syscalls, scheduling, manifest output and process startup).</sub>
