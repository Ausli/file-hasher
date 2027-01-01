**Core hashing (AVX2 path vs OpenSSL 3.5.5)**

| Algorithm | file-hasher | OpenSSL 3.5.5 | Relative |
| :--- | ---: | ---: | ---: |
| SHA-256 | 524 MB/s | 524 MB/s | 100% |
| SHA-384 | 843 MB/s | 833 MB/s | 101% |
| SHA-512 | 841 MB/s | 833 MB/s | 101% |
| MD5 | 766 MB/s | 773 MB/s | 99% |

**Windows end-to-end (vs OpenHashTab)**

| Scenario | file-hasher | OpenHashTab | Relative |
| :--- | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1313 MB/s | 1344 MB/s | 98% |
| Single 1 GiB · triple | 515 MB/s | 475 MB/s | 108% |
| Many files 1 GiB · SHA-256 `-g` | 2926 MB/s | 2645 MB/s | 111% |
| Many files 1 GiB · triple `-g` | 706 MB/s | 634 MB/s | 111% |
| Many files 1 GiB · triple `-c` | 701 MB/s | 638 MB/s | 110% |
| Small files 256 MiB · SHA-256 `-g` | 2327 MB/s | 2300 MB/s | 101% |
| Small files 256 MiB · triple `-g` | 624 MB/s | 598 MB/s | 104% |
| Small files 256 MiB · triple `-c` | 557 MB/s | 599 MB/s | 93% |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 9V74 80-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 3.5.5; Windows end-to-end: INTEL(R) XEON(R) PLATINUM 8573C, 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515. Ratios are same-machine paired/interleaved medians and are hardware-independent; absolute throughput is for reference only. Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub>
