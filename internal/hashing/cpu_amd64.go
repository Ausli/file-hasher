//go:build amd64 && !purego

package hashing

import "sync"

//go:noescape
func cpuid(eax, ecx uint32) (a, b, c, d uint32)

//go:noescape
func xgetbv() (eax, edx uint32)

var (
	cpuFeatOnce  sync.Once
	hasAVX2BMI2  bool
	hasSHA256Ext bool
)

func detectCPUFeatures() {
	maxLeaf, _, _, _ := cpuid(0, 0)
	if maxLeaf < 7 {
		return
	}
	_, _, c1, _ := cpuid(1, 0)
	const osxsave, avx = 1 << 27, 1 << 28
	if c1&osxsave == 0 || c1&avx == 0 {
		return
	}
	if xcr0, _ := xgetbv(); xcr0&0x6 != 0x6 { // XMM + YMM 状态
		return
	}
	_, b7, _, _ := cpuid(7, 0)
	const avx2, bmi1, bmi2, sha = 1 << 5, 1 << 3, 1 << 8, 1 << 29
	hasAVX2BMI2 = b7&avx2 != 0 && b7&bmi1 != 0 && b7&bmi2 != 0
	hasSHA256Ext = b7&sha != 0
}

// cpuHasAVX2BMI2 报告 CPU + 操作系统是否支持 AVX2 + BMI1 + BMI2（不关心 SHA-NI）。
func cpuHasAVX2BMI2() bool {
	cpuFeatOnce.Do(detectCPUFeatures)
	return hasAVX2BMI2
}
