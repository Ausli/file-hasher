package hashing

import (
	"encoding/hex"
	"slices"
	"testing"
)

// TestRegistryConsistency 验证算法注册表的元数据自洽：规范名/别名可归一化回自身、
// 摘要长度与实际输出一致、标准库与默认（NewState）构造都能产出正确长度的摘要。
func TestRegistryConsistency(t *testing.T) {
	algos := Algorithms()
	if len(algos) == 0 {
		t.Fatal("registry is empty")
	}
	seen := make(map[string]bool, len(algos))
	for _, name := range algos {
		if seen[name] {
			t.Fatalf("duplicate algorithm %q in registry", name)
		}
		seen[name] = true
		if got, ok := NormalizeName(name); !ok || got != name {
			t.Errorf("NormalizeName(%q) = %q, %v; want self", name, got, ok)
		}
		wantHex := HexLength(name)
		if wantHex <= 0 {
			t.Fatalf("%s: HexLength = %d", name, wantHex)
		}
		for label, newState := range map[string]func(string) (State, error){
			"NewStdState": NewStdState,
			"NewState":    NewState,
		} {
			st, err := newState(name)
			if err != nil {
				t.Errorf("%s %s: %v", label, name, err)
				continue
			}
			if err := st.Write([]byte("hello world\n")); err != nil {
				t.Errorf("%s %s Write: %v", label, name, err)
			}
			sum := st.Sum()
			st.Close()
			if got := len(hex.EncodeToString(sum)); got != wantHex {
				t.Errorf("%s %s: hex length = %d, want %d", label, name, got, wantHex)
			}
		}
	}

	for _, name := range DefaultAlgorithms() {
		if !IsSupported(name) {
			t.Errorf("default algorithm %q is not supported", name)
		}
	}
	for _, name := range NativeAlgorithms() {
		if !IsSupported(name) {
			t.Errorf("native algorithm %q is not supported", name)
		}
	}
	if NativeAvailable() != (len(NativeAlgorithms()) > 0) {
		t.Errorf("NativeAvailable disagrees with NativeAlgorithms: %v vs %v", NativeAvailable(), NativeAlgorithms())
	}
}

// TestAlgorithmsForHexLen 验证按十六进制长度查算法保持注册顺序（常见度从高到低）。
func TestAlgorithmsForHexLen(t *testing.T) {
	got := AlgorithmsForHexLen(64)
	want := []string{"SHA256", "SHA3-256", "BLAKE3"}
	if !slices.Equal(got, want) {
		t.Fatalf("AlgorithmsForHexLen(64) = %v, want %v", got, want)
	}
	if got := AlgorithmsForHexLen(8); got != nil {
		t.Fatalf("AlgorithmsForHexLen(8) = %v, want nil (short hashes not inferred)", got)
	}
	if name := NameFromHexLen(64); name != "SHA256" {
		t.Fatalf("NameFromHexLen(64) = %q, want SHA256", name)
	}
}
