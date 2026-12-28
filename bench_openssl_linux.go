//go:build benchsha256 && linux && cgo

package main

/*
#cgo LDFLAGS: -lcrypto
#include <stddef.h>
#include <openssl/evp.h>

static int bench_sha256_evp(const unsigned char *data, size_t n, unsigned char *out) {
	unsigned int outlen = 0;
	if (EVP_Digest(data, n, out, &outlen, EVP_sha256(), NULL) != 1) {
		return 0;
	}
	return outlen == 32;
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

// benchOpenSSLState 用 OpenSSL EVP 一次性哈希整块数据（与基准里 Write(data) 的调用方式一致）。
type benchOpenSSLState struct {
	out [32]byte
}

func (s *benchOpenSSLState) Write(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	var out [32]C.uchar
	if C.bench_sha256_evp((*C.uchar)(unsafe.Pointer(&p[0])), C.size_t(len(p)), &out[0]) == 0 {
		return fmt.Errorf("EVP_Digest failed")
	}
	for i := 0; i < 32; i++ {
		s.out[i] = byte(out[i])
	}
	return nil
}

func (s *benchOpenSSLState) Sum() []byte { return s.out[:] }
func (s *benchOpenSSLState) Close()      {}

func init() {
	benchOpenSSLFactory = func(name string) (hashState, error) {
		if name != "SHA256" {
			return nil, fmt.Errorf("unsupported algorithm %q", name)
		}
		return &benchOpenSSLState{}, nil
	}
}
