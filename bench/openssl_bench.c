/*
 * OpenSSL SHA256 吞吐基准（供 bench_sha256_amd64_test.go 以子进程方式调用）。
 *
 * 编译：gcc -O2 -o openssl_bench bench/openssl_bench.c -lcrypto
 * 运行：./openssl_bench [MiB]   默认 32
 * 输出：MBPS=<吞吐>  （内部预热 1 次 + 计时 3 次取中位数，只统计 EVP_Digest 本身耗时）
 *
 * 若 CPU 支持 SHA-NI，可在运行前设置 OPENSSL_ia32cap=":~0x20000000" 清掉
 * CPUID.7:EBX 的 SHA 位，让 OpenSSL 走 AVX2 路径，与自研 AVX2 对比同一指令路径。
 */
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>

#include <openssl/evp.h>

static double now_sec(void) {
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (double)ts.tv_sec + (double)ts.tv_nsec / 1e9;
}

int main(int argc, char **argv) {
    size_t mib = 32;
    if (argc > 1) {
        unsigned long v = strtoul(argv[1], NULL, 10);
        if (v > 0 && v <= 1024) {
            mib = (size_t)v;
        }
    }
    size_t size = mib << 20;
    unsigned char *data = (unsigned char *)malloc(size);
    if (data == NULL) {
        fprintf(stderr, "malloc failed\n");
        return 2;
    }
    /* 填充确定性数据（SHA256 与内容无关，只要每次一致即可） */
    uint32_t x = 123456789u;
    for (size_t i = 0; i < size; i++) {
        x = x * 1664525u + 1013904223u;
        data[i] = (unsigned char)(x >> 24);
    }

    unsigned char out[32];
    unsigned int outlen = 0;
    if (EVP_Digest(data, size, out, &outlen, EVP_sha256(), NULL) != 1 || outlen != 32) {
        fprintf(stderr, "EVP_Digest failed\n");
        free(data);
        return 3;
    }

    const int passes = 3;
    double times[3];
    for (int i = 0; i < passes; i++) {
        double t0 = now_sec();
        if (EVP_Digest(data, size, out, &outlen, EVP_sha256(), NULL) != 1) {
            fprintf(stderr, "EVP_Digest failed\n");
            free(data);
            return 3;
        }
        times[i] = now_sec() - t0;
    }
    /* 3 个数取中位数 */
    for (int i = 0; i < passes; i++) {
        for (int j = i + 1; j < passes; j++) {
            if (times[j] < times[i]) {
                double t = times[i];
                times[i] = times[j];
                times[j] = t;
            }
        }
    }
    double med = times[passes / 2];
    double mbps = (double)size / med / (1024.0 * 1024.0);
    printf("MBPS=%.1f\n", mbps);
    free(data);
    return 0;
}
