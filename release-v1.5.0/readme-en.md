**Core hashing (AVX2 path vs OpenSSL 4.1.1; AMD EPYC 7763 64-Core Processor)**

| Algorithm | file-hasher | OpenSSL 4.1.1 | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: |
| SHA-256 | 457 MB/s | 459 MB/s | ≈99.6% | 99.4–100.0 |
| SHA-384 | 711 MB/s | 724 MB/s | 98.3% | 98.1–98.3 |
| SHA-512 | 711 MB/s | 724 MB/s | 98.2% | 98.1–98.3 |
| MD5 | 672 MB/s | 679 MB/s | 99.1% | 99.0–99.1 |

**Windows end-to-end (vs OpenHashTab; AMD EPYC 7763 64-Core Processor)**

| Scenario | Upper bound | file-hasher | OpenHashTab | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1506 MB/s | 1418 MB/s (94%) | 1454 MB/s (97%) | 97.5% | 95.4–99.1 |
| Single 1 GiB · triple | 663 MB/s | 595 MB/s (90%) | 445 MB/s (67%) | 133.7% | 130.0–135.7 |
| Many files 1 GiB · SHA-256 `-g` | 5646 MB/s | 4299 MB/s (76%) | 3790 MB/s (67%) | 113.4% | 111.6–114.1 |
| Many files 1 GiB · triple `-g` | 796 MB/s | 775 MB/s (97%) | 608 MB/s (76%) | 127.5% | 126.0–128.0 |
| Many files 1 GiB · triple `-c` | 796 MB/s | 769 MB/s (97%) | 609 MB/s (76%) | 126.4% | 126.2–127.8 |
| Small files 256 MiB · SHA-256 `-g` | 5646 MB/s | 2838 MB/s (50%) | 2165 MB/s (38%) | 131.1% | 129.1–133.2 |
| Small files 256 MiB · triple `-g` | 796 MB/s | 680 MB/s (85%) | 550 MB/s (69%) | 123.6% | 122.7–124.3 |
| Small files 256 MiB · triple `-c` | 796 MB/s | 597 MB/s (75%) | 548 MB/s (69%) | 108.9% | 107.5–109.7 |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 7763 64-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 4.1.1; end-to-end: AMD EPYC 7763 64-Core Processor, 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515</sub><br>
<sub>Relative uses the peer as 100% (≈ marks a 95% CI crossing 100%); the 95% CI column is the within-run paired-round bootstrap interval (%); parenthesised percentages are the share of the upper bound. Ratios vary with CPU/runner — do not compare absolute MB/s across tables. Upper bound = same-machine pure-memory limit with the same implementation (slowest single-core algorithm for single-file, 4-thread for multi-file; ignoring I/O, scheduling, manifests and startup). Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub>
