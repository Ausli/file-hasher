**Core hashing (AVX2 path vs OpenSSL 3.5.5; AMD EPYC 9V45 96-Core Processor)**

| Algorithm | file-hasher | OpenSSL 3.5.5 | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: |
| SHA-256 | 762 MB/s | 763 MB/s | ≈100.0% | 99.0–100.3 |
| SHA-384 | 1227 MB/s | 1228 MB/s | ≈100.0% | 99.9–100.1 |
| SHA-512 | 1226 MB/s | 1227 MB/s | ≈99.8% | 99.4–100.0 |
| MD5 | 942 MB/s | 949 MB/s | 99.3% | 99.2–99.4 |

**Windows end-to-end (vs OpenHashTab; AMD EPYC 9V74 80-Core Processor)**

| Scenario | Upper bound | file-hasher | OpenHashTab | Relative | 95% CI |
| :--- | ---: | ---: | ---: | ---: | ---: |
| Single 1 GiB · SHA-256 | 1720 MB/s | 1652 MB/s (96%) | 1679 MB/s (98%) | 98.4% | 98.1–98.4 |
| Single 1 GiB · triple | 770 MB/s | 699 MB/s (91%) | 521 MB/s (68%) | 134% | 129–137 |
| Many files 1 GiB · SHA-256 `-g` | 6644 MB/s | 5059 MB/s (76%) | 4765 MB/s (72%) | 106.2% | 105.1–106.5 |
| Many files 1 GiB · triple `-g` | 922 MB/s | 909 MB/s (99%) | 701 MB/s (76%) | 129.6% | 129.2–130.1 |
| Many files 1 GiB · triple `-c` | 922 MB/s | 907 MB/s (98%) | 701 MB/s (76%) | 129.4% | 128.8–130.4 |
| Small files 256 MiB · SHA-256 `-g` | 6644 MB/s | 3217 MB/s (48%) | 2656 MB/s (40%) | 121% | 120–122 |
| Small files 256 MiB · triple `-g` | 922 MB/s | 787 MB/s (85%) | 628 MB/s (68%) | 125.2% | 124.4–125.4 |
| Small files 256 MiB · triple `-c` | 922 MB/s | 681 MB/s (74%) | 630 MB/s (68%) | 108.1% | 107.3–109.1 |

<sub>Measured on 2027-01-01; core hashing: AMD EPYC 9V45 96-Core Processor, 4 threads, Linux (ubuntu-latest), SHA-NI present (AVX2 path compared), go1.27.5, OpenSSL 3.5.5; end-to-end: AMD EPYC 9V74 80-Core Processor, 4 threads, Windows (windows-latest), go1.27.5, OpenHashTab 2a44515</sub><br>
<sub>Relative uses the peer as 100% (≈ marks a 95% CI crossing 100%); the 95% CI column is the within-run paired-round bootstrap interval (%); parenthesised percentages are the share of the upper bound. Ratios vary with CPU/runner — do not compare absolute MB/s across tables. Upper bound = same-machine pure-memory limit with the same implementation (slowest single-core algorithm for single-file, 4-thread for multi-file; ignoring I/O, scheduling, manifests and startup). Full data in [DEVELOPMENT.md](docs/DEVELOPMENT.md#性能).</sub>
